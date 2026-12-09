/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/

package document

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"

	"github.com/otmc-sw/rest/app/store"
)

// Config customizes the document module. A nil *Config in
// app.Config.Modules disables the module; a non-nil zero Config enables it
// with defaults.
type Config struct {
	// RegisterTreeRoutes mounts GET /documents/tree and
	// GET /documents/parent/:parent_id. Default true.
	RegisterTreeRoutes *bool
	// RegisterDeleteAll mounts DELETE /documents. Default true.
	RegisterDeleteAll *bool
}

func (c *Config) withDefaults() Config {
	out := *c
	if out.RegisterTreeRoutes == nil {
		v := true
		out.RegisterTreeRoutes = &v
	}
	if out.RegisterDeleteAll == nil {
		v := true
		out.RegisterDeleteAll = &v
	}
	return out
}

// Module is the document implementation of module.Module.
type Module struct {
	cfg Config
	db  *gorm.DB
}

// New creates the document module from cfg.
func New(cfg Config) *Module {
	return &Module{cfg: cfg.withDefaults()}
}

func (m *Module) Name() string { return "document" }

// Models exposes the documents, templates and instructions tables through
// the generated CRUD API.
func (m *Module) Models() []any {
	return []any{&Document{}, &Template{}, &Instruction{}}
}

// Setup wires the store and mounts the custom document routes.
func (m *Module) Setup(app *fiber.App, prefix string, mgr *store.Manager) error {
	m.db = mgr.GormDB()

	api := app.Group(prefix)
	if *m.cfg.RegisterTreeRoutes {
		api.Get("/documents/tree", m.GetTree)
		api.Get("/documents/parent/:parent_id?", m.GetByParent)
	}
	if *m.cfg.RegisterDeleteAll {
		api.Delete("/documents", m.DeleteAll)
	}
	return nil
}

// Shutdown releases module resources. The document module holds no
// background workers; kept for interface compliance.
func (m *Module) Shutdown() {}
