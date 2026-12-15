/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package migration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/otmc-sw/logger"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"github.com/otmc-sw/rest/module"
)

// BackupScheduler runs VACUUM INTO backups on a cron schedule. Enablement,
// expression and retention are read from module_settings (group "backup").
type BackupScheduler struct {
	db         *gorm.DB
	kv         *module.KV
	dir        string
	tmpDir     string
	filePrefix string

	cron       *cron.Cron
	mu         sync.RWMutex
	entryID    cron.EntryID
	running    bool
	maxBackups int
}

func NewScheduler(db *gorm.DB, kv *module.KV, dir, tmpDir, filePrefix string, maxBackups int) *BackupScheduler {
	if maxBackups <= 0 {
		maxBackups = defaultMaxBackups
	}
	return &BackupScheduler{
		db:         db,
		kv:         kv,
		dir:        dir,
		tmpDir:     tmpDir,
		filePrefix: filePrefix,
		cron:       cron.New(cron.WithSeconds()),
		maxBackups: maxBackups,
	}
}

func (s *BackupScheduler) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		logger.Warn("Scheduler is already running")
		return
	}

	s.cron.Start()
	s.running = true
	logger.Info("✅ Backup scheduler engine started")

	if err := s.reload(ctx); err != nil {
		logger.Error("Failed to load initial scheduler config: %v", err)
	}
}

func (s *BackupScheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}

	ctx := s.cron.Stop()
	<-ctx.Done()
	s.running = false
	logger.Info("⭕ Backup scheduler engine stopped.")
}

func (s *BackupScheduler) Reload(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reload(ctx)
}

func (s *BackupScheduler) reload(ctx context.Context) error {
	if s.entryID > 0 {
		s.cron.Remove(s.entryID)
		s.entryID = 0
	}

	enabled := s.kv.Get(ctx, settingsGroup, keyEnabled) == "true"
	logger.Debug("🔀 Scheduler reload: is_enabled=%v", enabled)

	if !enabled {
		logger.Info("🌿 Backup scheduler is disabled.")
		return nil
	}

	cronExpr := s.kv.Get(ctx, settingsGroup, keySchedule)
	if cronExpr == "" {
		cronExpr = defaultSchedule
	}

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	parsed, err := parser.Parse(cronExpr)
	if err != nil {
		return fmt.Errorf("parse cron expression %q: %w", cronExpr, err)
	}

	if mb := s.kv.Get(ctx, settingsGroup, keyMaxBackups); mb != "" {
		var n int
		if _, e := fmt.Sscanf(mb, "%d", &n); e == nil && n > 0 {
			s.maxBackups = n
		}
	}

	s.entryID = s.cron.Schedule(parsed, cron.FuncJob(func() {
		s.executeBackup()
	}))

	logger.Info("🔀 Backup scheduled with cron expression: %s (max backups: %d)", cronExpr, s.maxBackups)
	return nil
}

func (s *BackupScheduler) executeBackup() {
	logger.Info("Scheduled backup starting...")

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		logger.Error("Scheduled backup failed: create backup dir: %v", err)
		return
	}

	now := time.Now()
	backupFileName := fmt.Sprintf("%s_%s.db", s.filePrefix, now.Format("20060102_150405"))
	backupFilePath := filepath.Join(s.dir, backupFileName)

	// VACUUM INTO a temp file in the staging dir first, then move it into
	// the backup dir: a failed backup never leaves a partial .db behind and
	// the backup dir only contains finished files.
	if err := os.MkdirAll(s.tmpDir, 0o755); err != nil {
		logger.Error("Scheduled backup failed: create temp dir: %v", err)
		return
	}
	tmp, err := os.CreateTemp(s.tmpDir, s.filePrefix+"-*.tmp")
	if err != nil {
		logger.Error("Scheduled backup failed: create temp file: %v", err)
		return
	}
	tmpPath := tmp.Name()
	tmp.Close()
	os.Remove(tmpPath) // VACUUM INTO requires the target to not exist

	logger.Debug("🔀 Scheduled backup target: %s", backupFilePath)
	err = s.db.Exec(
		fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(tmpPath, "'", "''")),
	).Error
	if err != nil {
		os.Remove(tmpPath)
		logger.Error("Scheduled backup failed: VACUUM INTO: %v", err)
		return
	}

	if err := os.Rename(tmpPath, backupFilePath); err != nil {
		os.Remove(tmpPath)
		logger.Error("Scheduled backup failed: rename backup file: %v", err)
		return
	}

	fileInfo, err := os.Stat(backupFilePath)
	if err != nil {
		logger.Error("Scheduled backup failed: stat backup file: %v", err)
		return
	}

	logger.Info("Scheduled backup completed: %s (size: %d bytes)", backupFileName, fileInfo.Size())

	s.cleanupOldBackups(s.dir)
	s.cleanStaleTemps(s.tmpDir)
}

// cleanStaleTemps removes leftover staging files (prefix-*) older than an
// hour; a backup still in progress is kept.
func (s *BackupScheduler) cleanStaleTemps(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		n := entry.Name()
		if !strings.HasPrefix(n, s.filePrefix+"-") {
			continue
		}
		info, err := entry.Info()
		if err != nil || time.Since(info.ModTime()) <= time.Hour {
			continue
		}
		p := filepath.Join(dir, n)
		if err := os.Remove(p); err != nil {
			logger.Error("Cleanup: failed to remove stale temp file %s: %v", n, err)
		} else {
			logger.Debug("Cleanup: removed stale temp file %s", p)
		}
	}
}

func (s *BackupScheduler) cleanupOldBackups(backupDir string) {
	if s.maxBackups <= 0 {
		return
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		logger.Error("Cleanup: read backup dir failed: %v", err)
		return
	}

	var backupFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		n := entry.Name()
		if !strings.HasPrefix(n, s.filePrefix+"_") {
			continue
		}
		if !strings.HasSuffix(n, ".db") && !strings.HasSuffix(n, ".zip") {
			continue
		}
		backupFiles = append(backupFiles, n)
	}

	if len(backupFiles) <= s.maxBackups {
		logger.Debug("🧹 Cleanup: %d backup file(s), retention %d - nothing to remove", len(backupFiles), s.maxBackups)
		return
	}

	logger.Debug("🧹 Cleanup: %d backup file(s), retention %d", len(backupFiles), s.maxBackups)
	sort.Strings(backupFiles)

	filesToRemove := backupFiles[:len(backupFiles)-s.maxBackups]
	for _, f := range filesToRemove {
		fullPath := filepath.Join(backupDir, f)
		if err := os.Remove(fullPath); err != nil {
			logger.Error("Cleanup: failed to remove old backup %s: %v", f, err)
		} else {
			logger.Info("Cleanup: removed old backup %s", f)
		}
	}
}
