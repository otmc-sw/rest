/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package handlers

import (
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/otmc-sw/rest/pipeline"
)

// FileUploadRegister mounts the built-in file upload endpoint:
//
//	POST {prefix}/file/upload
//
// The request must be multipart/form-data with a "file" field. An optional
// "dir" query parameter selects a subdirectory under dir. Files are stored
// under dir (default "data/uploads") keeping their original names; no size
// or content-type validation is performed.
//
// It is registered after custom handlers so applications can override the
// route via RegisterHandlers.
func FileUploadRegister(app *fiber.App, prefix string, dir string) {
	if dir == "" {
		dir = "data/uploads"
	}
	base := filepath.Clean(dir)
	prefix = strings.TrimSuffix(prefix, "/")

	app.Post(prefix+"/file/upload", func(c *fiber.Ctx) error {
		dest := base
		if sub := c.Query("dir"); sub != "" {
			// Keep the upload inside base; reject traversal attempts.
			clean := filepath.Clean(filepath.Join(base, sub))
			if clean != base && !strings.HasPrefix(clean, base+string(filepath.Separator)) {
				return fiber.NewError(fiber.StatusBadRequest, "invalid dir")
			}
			dest = clean
		}
		return pipeline.Upload(newFiberContext(c)).
			Destination(dest).
			Respond()
	})
}
