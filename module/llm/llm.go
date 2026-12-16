/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
// Package llm provides a reusable LLM module for OTMC applications.
//
// Enable it via app.Config.Modules.LLM; the module mounts:
//
//	POST /llm/improver      generic prompt+content completion
//	POST /llm/generator     document generation from a short prompt
//	POST /llm/formatter     reformat content against a template
//	GET  /llm/configurator   status probe
//	GET  /llm/tester         connection test
//	POST /llm/loader         reload provider settings from module_settings
//
// Provider configuration (provider, api keys, models) is stored in the shared
// module_settings table under group "llm" and can be edited through the
// generated CRUD API at /api/module_setting.
package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/otmc-sw/logger"
	"gorm.io/gorm"

	"github.com/otmc-sw/rest/app/store"
	"github.com/otmc-sw/rest/module"
)

// Default prompt templates. They may be overridden through Config; placeholders
// use {{name}} syntax and are substituted per request.
const (
	defaultEditorTemplate = `
## AI Role
You are a helpful AI Editor Assistant. Always edit and update only the existing content while preserving its original structure, formatting, and organization.
Return only the revised content, without any additional text, comments, explanations, or metadata.
Return the output in Markdown format.
Preserve the original language of the content. Do not translate unless explicitly requested.

`
	defaultGeneratorTemplate = `
## AI Role
You are a helpful AI Document Generator Assistant. Generate a well-structured document based on the following request.
The document should be in Markdown format with proper headings, sections, and formatting.
Return only the result, no additional text, comments or explanations.

## User Request:
{{request}}

`
	defaultFormatterTemplate = `
## AI Role
You are a helpful AI Document Formatter Assistant. Reformats the given content to match the structure and style of a provided template.

## Instructions:
- Analyze the template structure below and adapt the user's content to match it.
- Keep the original meaning and information intact.
- Use Markdown formatting consistent with the template.
- Return only the formatted content, no additional text, comments or explanations.

## Template:
{{template}}

## User Content to Format:
{{content}}

`
)

// TemplateResolver loads the template content used by POST /llm/formatter
// when the request body does not carry a template but provides template_id.
// The host application
// injects it (e.g. to read its own templates table); when nil the :id
// endpoint answers 503 unless the body supplies the template.
type TemplateResolver func(ctx context.Context, id uint64) (string, error)

// Config customizes the LLM module. A nil *Config in app.Config.Modules
// disables the module; a non-nil zero Config enables it with defaults.
type Config struct {
	// Prompt templates; empty values fall back to the built-in defaults.
	EditorTemplate    string
	GeneratorTemplate string
	FormatterTemplate string

	// TemplateResolver resolves template_id from POST /llm/formatter
	// into template text. Only needed when the request body omits the
	// template; POST /llm/formatter always takes it from the body when provided.
	TemplateResolver TemplateResolver

	// LogFile receives request/response logs. Default "data/logs/llm.log";
	// empty disables file logging.
	LogFile string
}

func (c *Config) withDefaults() Config {
	out := *c
	if out.EditorTemplate == "" {
		out.EditorTemplate = defaultEditorTemplate
	}
	if out.GeneratorTemplate == "" {
		out.GeneratorTemplate = defaultGeneratorTemplate
	}
	if out.FormatterTemplate == "" {
		out.FormatterTemplate = defaultFormatterTemplate
	}
	if out.LogFile == "" {
		out.LogFile = "data/logs/llm.log"
	}
	return out
}

// Module is the LLM implementation of module.Module.
type Module struct {
	cfg    Config
	db     *gorm.DB
	kv     *module.KV
	logger *logger.Logger

	mu     sync.RWMutex
	client *Client
}

// New creates the LLM module from cfg.
func New(cfg Config) *Module {
	return &Module{cfg: cfg.withDefaults()}
}

func (m *Module) Name() string { return "llm" }

// Models exposes the shared module_settings table (group "llm") and
// instructions table through the generated CRUD API.
func (m *Module) Models() []any { return []any{&module.Setting{}, &module.Instruction{}} }

// Client returns the active LLM client, or nil when none could be created.
func (m *Module) Client() *Client {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.client
}

func (m *Module) setClient(c *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.client = c
}

// Setup wires the store, builds the initial LLM client and mounts the routes.
func (m *Module) Setup(app *fiber.App, prefix string, mgr *store.Manager) error {
	m.db = mgr.GormDB()
	m.kv = module.NewKV(m.db)
	m.logger = logger.New(logger.WithFile(m.cfg.LogFile))

	ctx := context.Background()
	m.kv.SeedDefaults(ctx, "llm", map[string]string{
		"provider":       "gemini",
		"gemini_api_key": "NA",
		"gemini_model":   "gemini-2.5-flash",
		"ollama_url":     "http://localhost:11434",
		"ollama_model":   "llama3.1",
		"groq_model":     "openai/gpt-oss-20b",
		"groq_api_key":   "NA",
	})
	m.seedInstructions()
	llmConfig, err := m.loadConfig(ctx)
	if err != nil {
		m.logger.Warn("Failed to load LLM settings, using defaults: %v", err)
	}
	m.logger.Info("🤖 LLM Provider: %s", llmConfig.Provider)

	if client, err := NewFactory(llmConfig).CreateClient(ctx); err != nil {
		m.logger.Warn("Failed to create LLM client: %v", err)
	} else {
		m.setClient(client)
		m.logger.Info("✅ LLM client initialized.")
	}

	api := app.Group(prefix)
	api.Post("/llm/improver", m.Improve)
	api.Post("/llm/generator", m.Generate)
	api.Post("/llm/formatter", m.Format)
	api.Get("/llm/configurator", m.Config)
	api.Get("/llm/tester", m.Test)
	api.Post("/llm/loader", m.Reload)
	return nil
}

// Shutdown releases module resources. The LLM module holds no background
// workers; kept for interface compliance.
func (m *Module) Shutdown() {}

func (m *Module) requireClient() (*Client, error) {
	client := m.Client()
	if client == nil {
		return nil, fmt.Errorf("LLM client is not initialized")
	}
	return client, nil
}

func render(template, key, value string) string {
	return strings.ReplaceAll(template, "{{"+key+"}}", value)
}
