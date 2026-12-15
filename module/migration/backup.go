/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package migration

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/otmc-sw/logger"
	rest "github.com/otmc-sw/rest"
)

// BackupFile describes one stored backup.
type BackupFile struct {
	Filename  string `json:"filename"`
	Filesize  int64  `json:"filesize"`
	Timestamp string `json:"timestamp"`
	Message   string `json:"message"`
}

// RestoreRequest is the body of POST /backup/restore.
type RestoreRequest struct {
	Filename string `json:"filename"`
}

// SchedulerConfig is the payload of GET/PATCH /backup/scheduler.
type SchedulerConfig struct {
	Enabled        bool   `json:"enabled"`
	CronExpression string `json:"cronExpression"`
	MaxBackups     int    `json:"maxBackups"`
}

// DoBackup snapshots the live database via VACUUM INTO.
func (m *Module) DoBackup() (BackupFile, error) {
	if err := m.ensureSQLite(); err != nil {
		return BackupFile{}, err
	}
	d, err := m.BackupDir()
	if err != nil {
		return BackupFile{}, err
	}

	name := fmt.Sprintf("%s_%s.db", m.cfg.FilenamePrefix, time.Now().Format("20060102_150405"))
	path := filepath.Join(d, name)

	// VACUUM INTO a temp file in the staging dir first, then move it into
	// the backup dir: a failed backup never leaves a partial .db behind and
	// the backup dir only contains finished files.
	tmpDir, err := m.TempDir()
	if err != nil {
		return BackupFile{}, err
	}
	tmp, err := os.CreateTemp(tmpDir, m.cfg.FilenamePrefix+"-*.tmp")
	if err != nil {
		return BackupFile{}, fmt.Errorf("create temp backup file: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	os.Remove(tmpPath) // VACUUM INTO requires the target to not exist

	logger.Debug("🗄️ DoBackup: VACUUM INTO %s", tmpPath)
	stmt := fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(tmpPath, "'", "''"))
	if err := m.db.Exec(stmt).Error; err != nil {
		os.Remove(tmpPath)
		logger.Error("❌ DoBackup failed: VACUUM INTO: %v", err)
		return BackupFile{}, err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return BackupFile{}, fmt.Errorf("rename backup file: %w", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return BackupFile{}, err
	}

	logger.Debug("✅ DoBackup completed: %s (size: %d bytes)", name, info.Size())
	m.pruneBackups(context.Background())
	return BackupFile{Filename: name, Filesize: info.Size(), Timestamp: info.ModTime().Format(time.RFC3339)}, nil
}

// pruneBackups enforces the max_backups retention after a manual backup so
// API-triggered backups cannot accumulate without bound (previously only the
// scheduler cleaned up old files).
func (m *Module) pruneBackups(ctx context.Context) {
	maxKeep := m.parseMaxBackups(ctx)
	if maxKeep <= 0 {
		return
	}

	d, err := m.BackupDir()
	if err != nil {
		logger.Error("🧹 Prune backups: %v", err)
		return
	}

	entries, err := os.ReadDir(d)
	if err != nil {
		logger.Error("🧹 Prune backups: read dir failed: %v", err)
		return
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasPrefix(n, m.cfg.FilenamePrefix+"_") {
			continue
		}
		if !strings.HasSuffix(n, ".db") && !strings.HasSuffix(n, ".zip") {
			continue
		}
		names = append(names, n)
	}

	sort.Strings(names)
	for _, n := range names[:max(0, len(names)-maxKeep)] {
		p := filepath.Join(d, n)
		if err := os.Remove(p); err != nil {
			logger.Error("🧹 Prune backups: failed to remove %s: %v", n, err)
		} else {
			logger.Debug("🧹 Prune backups: removed old backup %s", n)
		}
	}

	m.cleanStaleTemps()
}

// cleanStaleTemps removes leftover staging files (prefix-*) older than an
// hour; a backup still in progress is kept.
func (m *Module) cleanStaleTemps() {
	if m.cfg.TempDir == "" {
		return
	}
	entries, err := os.ReadDir(m.cfg.TempDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasPrefix(n, m.cfg.FilenamePrefix+"-") {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) <= time.Hour {
			continue
		}
		p := filepath.Join(m.cfg.TempDir, n)
		if err := os.Remove(p); err != nil {
			logger.Error("🧹 Prune backups: failed to remove stale temp file %s: %v", n, err)
		} else {
			logger.Debug("🧹 Prune backups: removed stale temp file %s", p)
		}
	}
}

// DoRestore copies every table from the attached backup database into the
// live one inside a single transaction, so no reconnect is needed.
func (m *Module) DoRestore(filename string) (BackupFile, error) {
	if err := m.ensureSQLite(); err != nil {
		return BackupFile{}, err
	}
	p, err := m.BackupPath(filename)
	if err != nil {
		return BackupFile{}, err
	}

	logger.Debug("♻️ DoRestore: restoring from %s", p)
	attach := fmt.Sprintf(`ATTACH DATABASE '%s' AS restore_db`, strings.ReplaceAll(p, "'", "''"))
	if err := m.db.Exec(attach).Error; err != nil {
		return BackupFile{}, fmt.Errorf("attach backup database: %w", err)
	}
	defer m.db.Exec(`DETACH DATABASE restore_db`)

	// foreign_keys cannot change inside a transaction.
	if err := m.db.Exec(`PRAGMA foreign_keys = OFF`).Error; err != nil {
		return BackupFile{}, fmt.Errorf("disable foreign keys: %w", err)
	}
	defer m.db.Exec(`PRAGMA foreign_keys = ON`)

	tx := m.db.Begin()
	if tx.Error != nil {
		return BackupFile{}, fmt.Errorf("begin restore transaction: %w", tx.Error)
	}
	defer tx.Rollback()

	var tables []string
	if err := tx.Raw(`SELECT name FROM restore_db.sqlite_master WHERE type = 'table'`).Scan(&tables).Error; err != nil {
		return BackupFile{}, fmt.Errorf("list backup tables: %w", err)
	}
	logger.Debug("♻️ DoRestore: found %d table(s) in backup: %v", len(tables), tables)

	for _, table := range tables {
		if strings.HasPrefix(table, "sqlite_") {
			continue
		}
		logger.Debug("♻️ DoRestore: copying table %s", table)
		if err := tx.Exec(fmt.Sprintf(`DELETE FROM "%s"`, table)).Error; err != nil {
			return BackupFile{}, fmt.Errorf("clear table %s: %w", table, err)
		}
		if err := tx.Exec(fmt.Sprintf(`INSERT INTO "%s" SELECT * FROM "restore_db"."%s"`, table, table)).Error; err != nil {
			return BackupFile{}, fmt.Errorf("restore table %s: %w", table, err)
		}
	}

	// Keep AUTOINCREMENT sequences in sync when the backup has them.
	var seqCount int64
	if err := tx.Raw(`SELECT COUNT(*) FROM restore_db.sqlite_master WHERE type = 'table' AND name = 'sqlite_sequence'`).Scan(&seqCount).Error; err == nil && seqCount > 0 {
		_ = tx.Exec(`DELETE FROM "sqlite_sequence"`).Error
		_ = tx.Exec(`INSERT INTO "sqlite_sequence" SELECT * FROM "restore_db"."sqlite_sequence"`).Error
	}

	if err := tx.Commit().Error; err != nil {
		return BackupFile{}, fmt.Errorf("commit restore: %w", err)
	}

	logger.Debug("✅ DoRestore completed: %s", filename)
	return BackupFile{Filename: filename, Message: "Database restored successfully"}, nil
}

// ListBackups returns metadata for every file in the backup dir.
func (m *Module) ListBackups() ([]BackupFile, error) {
	d, err := m.BackupDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(d)
	if err != nil {
		return nil, err
	}

	backups := make([]BackupFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		if info == nil {
			continue
		}
		backups = append(backups, BackupFile{
			Filename:  e.Name(),
			Filesize:  info.Size(),
			Timestamp: info.ModTime().Format(time.RFC3339),
		})
	}
	logger.Debug("📂 ListBackups: found %d backup file(s) in %s", len(backups), d)
	return backups, nil
}

// RemoveBackup deletes a stored backup file.
func (m *Module) RemoveBackup(encodedName string) error {
	filename, err := url.PathUnescape(encodedName)
	if err != nil {
		return rest.NewError().BadRequest().Summary("invalid filename").Build()
	}

	p, err := m.BackupPath(filename)
	if err != nil {
		return err
	}

	logger.Debug("🗑️ RemoveBackup: deleting %s", p)
	if err := os.Remove(p); err != nil {
		if os.IsNotExist(err) {
			return rest.NewError().NotFound().Summary("Backup file not found: " + filename).Build()
		}
		return err
	}
	return nil
}
