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
	filePrefix string

	cron       *cron.Cron
	mu         sync.RWMutex
	entryID    cron.EntryID
	running    bool
	maxBackups int
}

func NewScheduler(db *gorm.DB, kv *module.KV, dir, filePrefix string, maxBackups int) *BackupScheduler {
	if maxBackups <= 0 {
		maxBackups = defaultMaxBackups
	}
	return &BackupScheduler{
		db:         db,
		kv:         kv,
		dir:        dir,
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

	err := s.db.Exec(
		fmt.Sprintf(`VACUUM INTO '%s'`, strings.ReplaceAll(backupFilePath, "'", "''")),
	).Error
	if err != nil {
		logger.Error("Scheduled backup failed: VACUUM INTO: %v", err)
		return
	}

	fileInfo, err := os.Stat(backupFilePath)
	if err != nil {
		logger.Error("Scheduled backup failed: stat backup file: %v", err)
		return
	}

	logger.Info("Scheduled backup completed: %s (size: %d bytes)", backupFileName, fileInfo.Size())

	s.cleanupOldBackups(s.dir)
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
		backupFiles = append(backupFiles, entry.Name())
	}

	if len(backupFiles) <= s.maxBackups {
		return
	}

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
