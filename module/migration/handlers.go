/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package migration

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/otmc-sw/logger"

	rest "github.com/otmc-sw/rest"
	apphandlers "github.com/otmc-sw/rest/app/handlers"
)

func (m *Module) GetBackupFiles(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, []BackupFile, []BackupFile](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			return m.ListBackups()
		}).
		Respond()
}

func (m *Module) CreateBackup(c *fiber.Ctx) error {
	return rest.
		Create[struct{}, struct{}, BackupFile, BackupFile](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			return m.DoDirectoryBackup()
		}).
		Respond()
}

func (m *Module) RestoreBackup(c *fiber.Ctx) error {
	return rest.
		Create[RestoreRequest, struct{}, BackupFile, BackupFile](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Exec(func(ctx rest.Context, req RestoreRequest, params struct{}, id any) (any, error) {
			logger.Debug("♻️ RestoreBackup request: filename=%s", req.Filename)
			if strings.HasSuffix(strings.ToLower(req.Filename), ".zip") {
				return m.DoDirectoryRestore(req.Filename)
			}
			return m.DoRestore(req.Filename)
		}).
		Respond()
}

func (m *Module) DeleteBackup(c *fiber.Ctx) error {
	return rest.
		Delete[struct{}, struct{}, struct{}, map[string]interface{}](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			return nil, m.RemoveBackup(ctx.Param("filename"))
		}).
		Respond()
}

func (m *Module) DownloadBackup(c *fiber.Ctx) error {
	name := c.Params("filename")
	if name == "" {
		return rest.BadRequest("Filename is required", errors.New("empty filename"))
	}

	filename, err := url.PathUnescape(name)
	if err != nil {
		return rest.BadRequest("Invalid filename", err)
	}

	p, err := m.BackupPath(filename)
	if err != nil {
		return rest.InternalError("Get backup file path failed", err)
	}

	logger.Debug("⬇️ DownloadBackup: %s -> %s", filename, p)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return rest.NotFound("Backup file not found: "+filename, nil)
	}

	return c.SendFile(p, true)
}

func (m *Module) UploadRestore(c *fiber.Ctx) error {
	file, err := c.FormFile("file")
	if err != nil {
		return rest.BadRequest("File upload is required", err)
	}

	lower := strings.ToLower(file.Filename)
	logger.Debug("📤 UploadRestore: file=%s size=%d", file.Filename, file.Size)
	if !strings.HasSuffix(lower, ".db") && !strings.HasSuffix(lower, ".zip") {
		return rest.BadRequest("Only .db or .zip files are allowed", errors.New("unsupported file type"))
	}

	d, err := m.BackupDir()
	if err != nil {
		return rest.InternalError("Get backup dir failed", err)
	}

	p := filepath.Join(d, "upload_"+file.Filename)
	if err := c.SaveFile(file, p); err != nil {
		return rest.InternalError("Save uploaded file failed", err)
	}

	var result BackupFile
	if strings.HasSuffix(lower, ".zip") {
		result, err = m.DoDirectoryRestoreFromPath(p, file.Filename)
	} else {
		result, err = m.DoRestore(p)
		if err == nil {
			result = BackupFile{Filename: file.Filename, Message: "Database restored successfully"}
		}
	}
	os.Remove(p)
	if err != nil {
		return rest.InternalError("Restore backup failed", err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    result,
	})
}

func (m *Module) GetSchedulerConfig(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, SchedulerConfig, SchedulerConfig](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			cfg := SchedulerConfig{
				Enabled:        m.settingValue(ctx.Context(), settingsGroup, keyEnabled) == "true",
				CronExpression: m.settingValue(ctx.Context(), settingsGroup, keySchedule),
				MaxBackups:     m.parseMaxBackups(ctx.Context()),
			}
			if cfg.CronExpression == "" {
				cfg.CronExpression = defaultSchedule
			}
			return cfg, nil
		}).
		Respond()
}

func (m *Module) UpdateSchedulerConfig(c *fiber.Ctx) error {
	return rest.
		Update[SchedulerConfig, struct{}, SchedulerConfig, SchedulerConfig](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Exec(func(ctx rest.Context, req SchedulerConfig, params struct{}, id any) (any, error) {
			logger.Debug("⚙️ UpdateSchedulerConfig: enabled=%v cron=%q maxBackups=%d", req.Enabled, req.CronExpression, req.MaxBackups)
			v := "false"
			if req.Enabled {
				v = "true"
			}

			m.updateSettingValue(ctx.Context(), settingsGroup, keyEnabled, v)
			m.updateSettingValue(ctx.Context(), settingsGroup, keySchedule, req.CronExpression)

			if req.MaxBackups > 0 {
				m.updateSettingValue(ctx.Context(), settingsGroup, keyMaxBackups, strconv.Itoa(req.MaxBackups))
			}

			if m.scheduler != nil {
				m.scheduler.Reload(ctx.Context())
			}

			return req, nil
		}).
		Respond()
}
