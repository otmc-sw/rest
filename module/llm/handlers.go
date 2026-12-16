/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"

	rest "github.com/otmc-sw/rest"
	apphandlers "github.com/otmc-sw/rest/app/handlers"
)

// Request is the unified body accepted by all LLM endpoints. Each handler
// reads only the fields relevant to its operation.
type Request struct {
	Type            string  `json:"type"`
	Instruction     string  `json:"prompt"`
	InstructionName string  `json:"instruction"`
	Content         string  `json:"content"`
	Template        string  `json:"template"`
	TemplateID      *uint64 `json:"template_id"`
	DocID           *int64  `json:"doc_id"`
	Title           *string `json:"title"`
}

// Response is the unified body returned by all LLM endpoints.
type Response struct {
	Type     string `json:"type,omitempty"`
	Response string `json:"response,omitempty"`
	Content  string `json:"content,omitempty"`
	Status   string `json:"status,omitempty"`
	Message  string `json:"message,omitempty"`
	Provider string `json:"provider,omitempty"`
}

func preview(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// Improve runs the editor template against request content.
func (m *Module) Improve(c *fiber.Ctx) error {
	return rest.
		Create[Request, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req Request) error {
			return rest.Validator().Required(req.Type).Required(req.Content).Process()
		}).
		Exec(func(ctx rest.Context, req Request, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			m.logger.Info("🔍 LLM Request received:")
			m.logger.Info("   Type: %s", req.Type)
			m.logger.Info("   Content length: %d chars", len(req.Content))
			m.logger.Info("   Instruction: \n%s", req.Instruction)
			m.logger.Info("   Content preview: \n%s", preview(req.Content, 500))

			promptText := m.cfg.EditorTemplate + req.Instruction
			promptText = strings.ReplaceAll(promptText, "{{content}}", req.Content)

			m.logger.Info("🚀 Sending to LLM:")
			m.logger.Info("   - Final prompt: %s", preview(promptText, 900))

			response, err := client.Generate(context.Background(), promptText)
			if err != nil {
				m.logger.Error("❌ LLM generation failed: %v", err)
				return nil, fmt.Errorf("LLM generation failed: %w", err)
			}

			m.logger.Info("✅ LLM Response received:")
			m.logger.Info("   Response length: %d chars", len(response))
			m.logger.Info("   Response preview: \n%s", preview(response, 800))

			return Response{
				Type:     req.Type,
				Response: response,
			}, nil
		}).
		Respond()
}

// Generate builds a full document from a short prompt.
func (m *Module) Generate(c *fiber.Ctx) error {
	return rest.
		Create[Request, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req Request) error {
			return rest.Validator().Required(req.Instruction).Process()
		}).
		Exec(func(ctx rest.Context, req Request, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			m.logger.Info("📄 Document generation request received:")
			m.logger.Info("   Prompt length: %d chars", len(req.Instruction))
			m.logger.Info("   Prompt preview: %s", preview(req.Instruction, 100))

			tmpl := m.cfg.GeneratorTemplate
			if req.InstructionName != "" {
				loaded, err := m.loadInstruction(req.InstructionName)
				if err != nil {
					return nil, rest.NotFound("Instruction not found", err)
				}
				tmpl = loaded
			}
			promptText := render(tmpl, "request", req.Instruction)

			m.logger.Info("🚀 Sending document generation request to LLM:")
			m.logger.Info("   Final prompt: %s", preview(promptText, 800))

			response, err := client.Generate(context.Background(), promptText)
			if err != nil {
				m.logger.Error("❌ Document generation failed: %v", err)
				return nil, rest.InternalError("Document generation failed", err)
			}

			m.logger.Info("✅ Document generated successfully:")
			m.logger.Info("   Response length: %d chars", len(response))
			m.logger.Info("   Response preview: \n%s", preview(response, 800))

			return Response{Content: response}, nil
		}).
		Respond()
}

// Format reformats content against the template supplied in the
// request body. When the body carries no template, it falls back to the
// template resolved by Config.TemplateResolver for template_id.
func (m *Module) Format(c *fiber.Ctx) error {
	return rest.
		Create[Request, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req Request) error {
			return rest.Validator().Required(req.Content).Process()
		}).
		Exec(func(ctx rest.Context, req Request, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			templateContent := req.Template
			if templateContent == "" {
				if m.cfg.TemplateResolver == nil || req.TemplateID == nil {
					return nil, rest.ServiceUnavailable("No template resolver configured or template_id missing", errors.New("template resolver is nil or template_id is nil"))
				}

				templateContent, err = m.cfg.TemplateResolver(ctx.Context(), *req.TemplateID)
				if err != nil {
					return nil, rest.InternalError("Failed to load template", err)
				}
			}

			m.logger.Info("🎨 Document format request received:")
			if req.DocID != nil {
				m.logger.Info("   Document ID: %d", *req.DocID)
			}
			if req.Title != nil {
				m.logger.Info("   Title: %s", *req.Title)
			}
			m.logger.Info("   Content length: %d chars", len(req.Content))
			m.logger.Info("   Template length: %d chars", len(templateContent))

			promptText := render(m.cfg.FormatterTemplate, "template", templateContent)
			promptText = render(promptText, "content", req.Content)

			m.logger.Info("🚀 Sending format request to LLM:")
			m.logger.Info("   Final prompt length: %d chars", len(promptText))

			response, err := client.Generate(context.Background(), promptText)
			if err != nil {
				m.logger.Error("❌ Document formatting failed: %v", err)
				return nil, rest.InternalError("Document formatting failed", err)
			}

			m.logger.Info("✅ Document formatted successfully:")
			m.logger.Info("   Response length: %d chars", len(response))

			return Response{Content: response}, nil
		}).
		Respond()
}

// Config reports module status.
func (m *Module) Config(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			return Response{Status: "configured"}, nil
		}).
		Respond()
}

// Test pings the provider with a trivial prompt.
func (m *Module) Test(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			response, err := client.Generate(context.Background(), "Reply with 'OK' if you received this message.")
			if err != nil {
				m.logger.Error("❌ LLM connection test failed: %v", err)
				return nil, rest.InternalError("LLM connection test failed", err)
			}
			return Response{Message: response}, nil
		}).
		Respond()
}

// Reload rebuilds the client from the persisted settings.
func (m *Module) Reload(c *fiber.Ctx) error {
	return rest.
		Create[struct{}, struct{}, Response, Response](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			llmConfig, err := m.loadConfig(ctx.Context())
			if err != nil {
				return nil, fmt.Errorf("failed to load LLM settings: %w", err)
			}

			newClient, err := NewFactory(llmConfig).CreateClient(ctx.Context())
			if err != nil {
				return nil, fmt.Errorf("failed to create LLM client: %w", err)
			}

			m.setClient(newClient)

			return Response{
				Status:   "success",
				Message:  "LLM client reloaded successfully",
				Provider: llmConfig.Provider,
			}, nil
		}).
		Respond()
}
