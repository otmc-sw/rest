/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/

package document

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/otmc-sw/rest/app/store"
)

// Config customizes the document module. A nil *Config in
// app.Config.Modules disables the module; a non-nil zero Config enables it
// with defaults.
type Config struct {
	// RegisterTreeRoutes mounts GET /documents/tree and
	// GET /documents/parent/:parent_id. Default true.
	RegisterTreeRoutes *bool
}

func (c *Config) withDefaults() Config {
	out := *c
	if out.RegisterTreeRoutes == nil {
		v := true
		out.RegisterTreeRoutes = &v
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
	m.seedInstructions()
	m.seedTemplates()

	api := app.Group(prefix)
	if *m.cfg.RegisterTreeRoutes {
		api.Get("/documents/tree", m.GetTree)
		api.Get("/documents/parent/:parent_id?", m.GetByParent)
	}
	return nil
}

// Shutdown releases module resources. The document module holds no
// background workers; kept for interface compliance.
func (m *Module) Shutdown() {}

var defaultInstructions = []Instruction{
	{
		Name:    "Improver",
		Content: "Improve the following text to make it clearer, more coherent, and professional while preserving its original meaning.\n{{content}}",
	},
	{
		Name:    "Fixer",
		Content: "Fix any spelling, grammar, and punctuation errors in the following text while keeping it natural and easy to read.\n{{content}}",
	},
	{
		Name:    "Expander",
		Content: "Expand the following text with additional details, explanations, and examples to make the ideas clearer and more complete.\n{{content}}",
	},
	{
		Name:    "Translator",
		Content: "Translate the following text into English while preserving its meaning and tone.\n{{content}}",
	},
	{
		Name:    "Formatter",
		Content: "Format the following text with a clear structure using appropriate headings, bullet points, and numbering to improve readability.\n{{content}}",
	},
	{
		Name:    "Rewriter",
		Content: "Rewrite the following text in a more formal and professional tone while preserving its original meaning and message.\n{{content}}",
	},
}

func (m *Module) seedInstructions() {
	for _, inst := range defaultInstructions {
		_ = m.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "name"}},
			DoNothing: true,
		}).Create(&inst).Error
	}
}
