/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package migration

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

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

	stmt := fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(path, "'", "''"))
	if err := m.db.Exec(stmt).Error; err != nil {
		return BackupFile{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return BackupFile{}, err
	}

	return BackupFile{Filename: name, Filesize: info.Size(), Timestamp: info.ModTime().Format(time.RFC3339)}, nil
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

	for _, table := range tables {
		if strings.HasPrefix(table, "sqlite_") {
			continue
		}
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

	if err := os.Remove(p); err != nil {
		if os.IsNotExist(err) {
			return rest.NewError().NotFound().Summary("Backup file not found: " + filename).Build()
		}
		return err
	}
	return nil
}
