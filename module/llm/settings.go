/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import (
	"context"

	"github.com/otmc-sw/rest/module"
)

const (
	settingsGroup = "llm"

	keyProvider     = "provider"
	keyGeminiAPIKey = "gemini_api_key"
	keyGeminiModel  = "gemini_model"
	keyOllamaURL    = "ollama_url"
	keyOllamaModel  = "ollama_model"
	keyGroqAPIKey   = "groq_api_key"
	keyGroqModel    = "groq_model"
)

// Settings is the provider configuration persisted in module_settings.
type Settings struct {
	Provider     string `json:"provider"`
	GeminiAPIKey string `json:"gemini_api_key,omitempty"`
	GeminiModel  string `json:"gemini_model"`
	OllamaURL    string `json:"ollama_url"`
	OllamaModel  string `json:"ollama_model"`
	GroqAPIKey   string `json:"groq_api_key,omitempty"`
	GroqModel    string `json:"groq_model"`
}

// DefaultSettings returns the built-in provider defaults.
func DefaultSettings() *Settings {
	return &Settings{
		Provider:    "ollama",
		GeminiModel: "gemini-3.0-flash",
		OllamaURL:   "http://localhost:11434",
		OllamaModel: "llama3.2",
	}
}

// loadConfig reads the "llm" group from module_settings, falling back to
// defaults for missing or empty values.
func (m *Module) loadConfig(ctx context.Context) (*Settings, error) {
	cfg := DefaultSettings()

	kv := module.NewKV(m.db)
	get := func(key string) string { return kv.Get(ctx, settingsGroup, key) }

	for _, row := range []struct {
		key string
		dst *string
	}{
		{keyProvider, &cfg.Provider},
		{keyGeminiAPIKey, &cfg.GeminiAPIKey},
		{keyGeminiModel, &cfg.GeminiModel},
		{keyOllamaURL, &cfg.OllamaURL},
		{keyOllamaModel, &cfg.OllamaModel},
		{keyGroqAPIKey, &cfg.GroqAPIKey},
		{keyGroqModel, &cfg.GroqModel},
	} {
		if v := get(row.key); v != "" {
			*row.dst = v
		}
	}
	return cfg, nil
}
