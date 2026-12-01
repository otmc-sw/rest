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
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	rest "github.com/otmc-sw/rest"
	apphandlers "github.com/otmc-sw/rest/app/handlers"
)

type GenerateRequest struct {
	Type        string `json:"type"`
	Instruction string `json:"prompt"`
	Content     string `json:"content"`
}

type GenerateResponse struct {
	Type     string `json:"type"`
	Response string `json:"response"`
}

type GenerateDocumentRequest struct {
	Prompt string `json:"prompt"`
}

type GenerateDocumentResponse struct {
	Content string `json:"content"`
}

type FormatDocumentRequest struct {
	DocID    *int64  `json:"doc_id"`
	Title    *string `json:"title"`
	Content  string  `json:"content"`
	Template string  `json:"template"`
}

type FormatDocumentResponse struct {
	Content string `json:"content"`
}

type TestResponse struct {
	Message string `json:"message"`
}

type StatusResponse struct {
	Status string `json:"status"`
}

type ReloadResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Provider string `json:"provider"`
}

func preview(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// Generate runs the editor template against request content.
func (m *Module) Generate(c *fiber.Ctx) error {
	return rest.
		Create[GenerateRequest, struct{}, GenerateResponse, GenerateResponse](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req GenerateRequest) error {
			return rest.Validator().Required(req.Type).Required(req.Content).Process()
		}).
		Exec(func(ctx rest.Context, req GenerateRequest, params struct{}, id any) (any, error) {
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

			return GenerateResponse{
				Type:     req.Type,
				Response: response,
			}, nil
		}).
		Respond()
}

// GenerateDocument builds a full document from a short prompt.
func (m *Module) GenerateDocument(c *fiber.Ctx) error {
	return rest.
		Create[GenerateDocumentRequest, struct{}, GenerateDocumentResponse, GenerateDocumentResponse](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req GenerateDocumentRequest) error {
			return rest.Validator().Required(req.Prompt).Process()
		}).
		Exec(func(ctx rest.Context, req GenerateDocumentRequest, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			m.logger.Info("📄 Document generation request received:")
			m.logger.Info("   Prompt length: %d chars", len(req.Prompt))
			m.logger.Info("   Prompt preview: %s", preview(req.Prompt, 100))

			promptText := render(m.cfg.GeneratorTemplate, "request", req.Prompt)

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

			return GenerateDocumentResponse{Content: response}, nil
		}).
		Respond()
}

// FormatDocument reformats content against the template supplied in the
// request body. When the body carries no template, it falls back to the
// template resolved by Config.TemplateResolver for the :id path parameter.
func (m *Module) FormatDocument(c *fiber.Ctx) error {
	return rest.
		Create[FormatDocumentRequest, struct{}, FormatDocumentResponse, FormatDocumentResponse](apphandlers.FiberContext{Ctx: c}).
		Bind().
		Validate(func(req FormatDocumentRequest) error {
			return rest.Validator().Required(req.Content).Process()
		}).
		Exec(func(ctx rest.Context, req FormatDocumentRequest, params struct{}, id any) (any, error) {
			client, err := m.requireClient()
			if err != nil {
				return nil, rest.ServiceUnavailable("LLM is not available", err)
			}

			templateContent := req.Template
			if templateContent == "" {
				if m.cfg.TemplateResolver == nil {
					return nil, rest.ServiceUnavailable("No template resolver configured", errors.New("template resolver is nil"))
				}

				templateID, err := strconv.ParseUint(fmt.Sprint(id), 10, 64)
				if err != nil {
					return nil, rest.BadRequest("Invalid template id", err)
				}

				templateContent, err = m.cfg.TemplateResolver(ctx.Context(), templateID)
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

			return FormatDocumentResponse{Content: response}, nil
		}).
		Respond()
}

// Config reports module status.
func (m *Module) Config(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, StatusResponse, StatusResponse](apphandlers.FiberContext{Ctx: c}).
		Exec(func(ctx rest.Context, req struct{}, params struct{}, id any) (any, error) {
			return StatusResponse{Status: "configured"}, nil
		}).
		Respond()
}

// Test pings the provider with a trivial prompt.
func (m *Module) Test(c *fiber.Ctx) error {
	return rest.
		Get[struct{}, struct{}, TestResponse, TestResponse](apphandlers.FiberContext{Ctx: c}).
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
			return TestResponse{Message: response}, nil
		}).
		Respond()
}

// Reload rebuilds the client from the persisted settings.
func (m *Module) Reload(c *fiber.Ctx) error {
	return rest.
		Create[struct{}, struct{}, ReloadResponse, ReloadResponse](apphandlers.FiberContext{Ctx: c}).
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

			return ReloadResponse{
				Status:   "success",
				Message:  "LLM client reloaded successfully",
				Provider: llmConfig.Provider,
			}, nil
		}).
		Respond()
}
