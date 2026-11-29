/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import (
	"context"
	"fmt"
)

// Factory builds a Client from persisted Settings.
type Factory struct {
	config *Settings
}

func NewFactory(config *Settings) *Factory {
	return &Factory{config: config}
}

func (f *Factory) CreateClient(ctx context.Context) (*Client, error) {
	primary, fallback, err := f.createProviders()
	if err != nil {
		return nil, err
	}
	return NewClient(primary, fallback), nil
}

func (f *Factory) createProviders() (primary, fallback Provider, err error) {
	switch f.config.Provider {
	case "gemini":
		primary, err = NewGemini(f.config.GeminiAPIKey, f.config.GeminiModel)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create gemini client: %w", err)
		}
		fallback = primary
	case "groq":
		primary = NewGroq(f.config.GroqAPIKey, f.config.GroqModel)
		fallback = primary
	case "ollama", "":
		primary = NewOllama(f.config.OllamaURL, f.config.OllamaModel)
		fallback = primary
	default:
		primary = NewOllama(f.config.OllamaURL, f.config.OllamaModel)
		fallback = primary
	}
	return primary, fallback, nil
}
