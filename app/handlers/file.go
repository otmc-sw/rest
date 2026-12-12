/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	restcontext "github.com/otmc-sw/rest/context"
	resterrors "github.com/otmc-sw/rest/errors"
	"github.com/otmc-sw/rest/pipeline"
)

// FileResolver resolves the ":id" route parameter of the built-in file
// endpoints to an absolute path on disk. For upload routes the resolved
// path is used as the destination directory. Return a *fiber.Error to
// control the HTTP status code; any other error yields a 404 response.
type FileResolver func(c *fiber.Ctx, id string) (string, error)

// FileUploadHook is invoked after a successful upload through
// POST {prefix}/file/upload/:id. id is the raw route parameter and f
// describes the stored file.
type FileUploadHook func(ctx restcontext.Context, f *pipeline.File, id string) error

// FileRoutesRegister mounts the built-in file endpoints:
//
//	POST {prefix}/file/upload         multipart upload into dir (?dir= subdir)
//	POST {prefix}/file/upload/:id     multipart upload into the resolved path
//	GET  {prefix}/file/download/:id   attachment download
//	GET  {prefix}/file/preview/:id    inline preview (Content-Disposition: inline)
//	GET  {prefix}/file/read/:id       JSON { content, size }
//	PUT  {prefix}/file/update/:id     overwrite file content ({ content })
//
// The :id parameter is resolved to a disk path by resolver; for uploads it
// is the destination directory. When resolver is nil, id is treated as a
// single path segment under dir and traversal is rejected. uploadHook, when
// set, runs after each successful /file/upload/:id upload.
//
// It is registered after custom handlers so applications can override the
// routes via RegisterHandlers.
func FileRoutesRegister(app *fiber.App, prefix string, dir string, resolver FileResolver, uploadHook FileUploadHook) {
	if dir == "" {
		dir = "data/uploads"
	}
	base := filepath.Clean(dir)
	prefix = strings.TrimSuffix(prefix, "/")

	resolve := func(c *fiber.Ctx) (string, error) {
		id := c.Params("id")
		if resolver != nil {
			return resolver(c, id)
		}
		if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
			return "", fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("invalid file id %q", id))
		}
		return filepath.Join(base, id), nil
	}

	upload := func(c *fiber.Ctx, dest string, after func(restcontext.Context, *pipeline.File) error) error {
		p := pipeline.Upload(newFiberContext(c)).Destination(dest)
		if after != nil {
			p.After(after)
		}
		return p.Respond()
	}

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
		return upload(c, dest, nil)
	})

	app.Post(prefix+"/file/upload/:id", func(c *fiber.Ctx) error {
		id := c.Params("id")
		dest, err := resolve(c)
		if err != nil {
			return respondResolveError(c, err)
		}
		return upload(c, dest, func(ctx restcontext.Context, f *pipeline.File) error {
			if uploadHook == nil {
				return nil
			}
			return uploadHook(ctx, f, id)
		})
	})

	app.Get(prefix+"/file/download/:id", func(c *fiber.Ctx) error {
		src, err := resolve(c)
		if err != nil {
			return respondResolveError(c, err)
		}
		return pipeline.Download(newFiberContext(c)).
			Source(src).
			Respond()
	})

	app.Get(prefix+"/file/preview/:id", func(c *fiber.Ctx) error {
		src, err := resolve(c)
		if err != nil {
			return respondResolveError(c, err)
		}
		return pipeline.PreviewFileContent(newFiberContext(c)).
			Source(src).
			Respond()
	})

	app.Get(prefix+"/file/read/:id", func(c *fiber.Ctx) error {
		src, err := resolve(c)
		if err != nil {
			return respondResolveError(c, err)
		}
		return pipeline.ReadFileContent(newFiberContext(c)).
			Source(src).
			Respond()
	})

	app.Put(prefix+"/file/update/:id", func(c *fiber.Ctx) error {
		src, err := resolve(c)
		if err != nil {
			return respondResolveError(c, err)
		}
		return pipeline.UpdateFileContent(newFiberContext(c)).
			Source(src).
			Respond()
	})
}

// UploadStaticRegister serves uploaded files at /uploads from dir.
// It is registered by default so stored paths like /uploads/projects/logos/x.ico
// resolve to files under UploadDir (default data/uploads).
func UploadStaticRegister(app *fiber.App, dir string) {
	if dir == "" {
		dir = "data/uploads"
	}
	app.Static("/uploads", filepath.Clean(dir))
	app.All("/uploads/*", func(c *fiber.Ctx) error {
		return fiber.ErrNotFound
	})
}

// FileUploadRegister mounts only the built-in file upload endpoint. It is
// kept for backward compatibility; new code should use FileRoutesRegister.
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

// respondResolveError maps file resolver failures to HTTP error responses.
func respondResolveError(c *fiber.Ctx, err error) error {
	ctx := newFiberContext(c)
	var fe *fiber.Error
	if errors.As(err, &fe) {
		return resterrors.New().
			Code(fe.Code).
			Key(strings.ToUpper(strings.ReplaceAll(http.StatusText(fe.Code), " ", "_"))).
			Type(http.StatusText(fe.Code)).
			Summary(fe.Message).
			Detail(err.Error()).
			Send(ctx)
	}
	return resterrors.New().NotFound().
		Summary("file not found").
		Detail(err.Error()).
		Send(ctx)
}
