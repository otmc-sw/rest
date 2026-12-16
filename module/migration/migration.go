/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
// Package migration provides a reusable database backup/restore module for
// OTMC applications (SQLite only: VACUUM INTO / ATTACH DATABASE).
//
// Enable it via app.Config.Modules.Migration; the module mounts:
//
//	GET    /backup/files             list backup files
//	POST   /backup                   zip the data dir into a .zip archive
//	POST   /backup/restore           restore a stored .zip (data dir) or .db
//	DELETE /backup/:filename         delete a backup file
//	GET    /backup/:filename/download download a backup file
//	POST   /backup/upload            upload + restore a .zip or .db file
//	GET    /backup/scheduler         scheduler configuration
//	PATCH  /backup/scheduler         update scheduler configuration
//
// Scheduler settings (is_enabled, schedule, max_backups) live in the shared
// module_settings table under group "backup" and are editable through the
// generated CRUD API at /api/module_setting.
package migration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"github.com/otmc-sw/rest/app/store"
	"github.com/otmc-sw/rest/module"
)

const (
	settingsGroup     = "backup"
	keyEnabled        = "is_enabled"
	keySchedule       = "schedule"
	keyMaxBackups     = "max_backups"
	defaultSchedule   = "0 2 * * *"
	defaultMaxBackups = 5
	defaultBackupDir  = "data/backups"
	defaultFilePrefix = "backup"
	defaultDataDir    = "data"
)

// defaultArchiveExcludes are always applied to directory backups; patterns
// from Config.ArchiveExcludes are appended on top: logs, executables and
// temp files are noise that should not bloat archives.
var defaultArchiveExcludes = []string{
	"logs/**",
	"*.log",
	"*.exe",
	"*.tmp",
}

// Config customizes the migration module. A nil *Config in
// app.Config.Modules disables the module; a non-nil zero Config enables it
// with defaults.
type Config struct {
	// Dir is where backup .db/.zip files are stored. Default "data/backups/db".
	Dir string
	// FilenamePrefix prefixes generated backup filenames, e.g.
	// "<prefix>_20261129_120000.db". Default "backup".
	FilenamePrefix string
	// MaxBackups is the scheduler retention used when no value is stored in
	// module_settings. Default 10.
	MaxBackups int
	// DataDir is the directory archived by POST /backup into a .zip file.
	// Default "data".
	DataDir string
	// TempDir is the staging directory where in-progress backups are written
	// before being moved into Dir. Default "<DataDir>/tmp/backup".
	TempDir string
	// ArchiveIncludes/ArchiveExcludes are glob patterns (relative to
	// DataDir, `**` spans directories) applied to every directory backup.
	// Empty includes means "everything"; excludes always wins.
	// ArchiveExcludes is appended to the built-in defaults
	// (logs/**, *.log, *.exe, *.tmp). The backup directory itself is
	// always excluded.
	ArchiveIncludes []string
	ArchiveExcludes []string
}

func (c *Config) withDefaults() Config {
	out := *c
	if out.Dir == "" {
		out.Dir = defaultBackupDir
	}
	if out.FilenamePrefix == "" {
		out.FilenamePrefix = defaultFilePrefix
	}
	if out.MaxBackups <= 0 {
		out.MaxBackups = defaultMaxBackups
	}
	if out.DataDir == "" {
		out.DataDir = defaultDataDir
	}
	if out.TempDir == "" {
		out.TempDir = filepath.Join(out.DataDir, "tmp", "backup")
	}
	out.ArchiveExcludes = append(
		append([]string{}, defaultArchiveExcludes...),
		c.ArchiveExcludes...,
	)
	return out
}

// Module is the migration implementation of module.Module.
type Module struct {
	cfg Config
	db  *gorm.DB
	kv  *module.KV

	scheduler *BackupScheduler
}

// New creates the migration module from cfg.
func New(cfg Config) *Module {
	return &Module{cfg: cfg.withDefaults()}
}

func (m *Module) Name() string { return "migration" }

// Models exposes the shared module_settings table (group "backup") through
// the generated CRUD API.
func (m *Module) Models() []any { return []any{&module.Setting{}} }

// Setup wires the store, starts the backup scheduler and mounts the routes.
func (m *Module) Setup(app *fiber.App, prefix string, mgr *store.Manager) error {
	m.db = mgr.GormDB()
	m.kv = module.NewKV(m.db)

	ctx := context.Background()
	m.kv.SeedDefaults(ctx, settingsGroup, map[string]string{
		keyEnabled:    "false",
		keySchedule:   defaultSchedule,
		keyMaxBackups: strconv.Itoa(m.cfg.MaxBackups),
	})
	tmpDir, err := m.TempDir()
	if err != nil {
		return err
	}
	m.scheduler = NewScheduler(m.db, m.kv, m.cfg.Dir, tmpDir, m.cfg.FilenamePrefix, m.cfg.MaxBackups)
	m.scheduler.Start(ctx)

	api := app.Group(prefix)
	api.Get("/backup/files", m.GetBackupFiles)
	api.Post("/backup", m.CreateBackup)
	api.Post("/backup/restore", m.RestoreBackup)
	api.Delete("/backup/:filename", m.DeleteBackup)
	api.Get("/backup/:filename/download", m.DownloadBackup)
	api.Post("/backup/upload", m.UploadRestore)
	api.Get("/backup/scheduler", m.GetSchedulerConfig)
	api.Patch("/backup/scheduler", m.UpdateSchedulerConfig)
	return nil
}

// Shutdown stops the backup scheduler.
func (m *Module) Shutdown() {
	if m.scheduler != nil {
		m.scheduler.Stop()
	}
}

// settingValue returns the stored value for a (group, key) pair, or "".
func (m *Module) settingValue(ctx context.Context, group, key string) string {
	return m.kv.Get(ctx, group, key)
}

// updateSettingValue upserts the value for a (group, key) pair.
func (m *Module) updateSettingValue(ctx context.Context, group, key, value string) {
	m.kv.Set(ctx, group, key, value)
}

// BackupDir returns the configured backup directory, creating it if needed.
func (m *Module) BackupDir() (string, error) {
	if err := os.MkdirAll(m.cfg.Dir, 0o755); err != nil {
		return "", fmt.Errorf("create backup dir %q: %w", m.cfg.Dir, err)
	}
	return m.cfg.Dir, nil
}

// TempDir returns the staging directory for in-progress backups, creating
// it if needed. Backups are written here first and moved into Dir once
// complete, so Dir only ever contains finished files.
func (m *Module) TempDir() (string, error) {
	if err := os.MkdirAll(m.cfg.TempDir, 0o755); err != nil {
		return "", fmt.Errorf("create temp dir %q: %w", m.cfg.TempDir, err)
	}
	return filepath.Abs(m.cfg.TempDir)
}

// BackupPath resolves a (possibly relative) filename inside the backup dir.
func (m *Module) BackupPath(filename string) (string, error) {
	d, err := m.BackupDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, filepath.Base(filename)), nil
}

// ensureSQLite guards SQLite-only backup operations.
func (m *Module) ensureSQLite() error {
	if m.db == nil || m.db.Dialector.Name() != "sqlite" {
		return fmt.Errorf("database backup is only supported on sqlite")
	}
	return nil
}

// parseMaxBackups reads the stored retention, falling back to the configured
// default.
func (m *Module) parseMaxBackups(ctx context.Context) int {
	if v := m.settingValue(ctx, settingsGroup, keyMaxBackups); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return m.cfg.MaxBackups
}
