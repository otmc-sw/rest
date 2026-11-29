/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import "context"

// Provider is a single LLM backend.
type Provider interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

// Client tries the primary provider and falls back to the secondary one.
type Client struct {
	primary  Provider
	fallback Provider
}

func NewClient(primary, fallback Provider) *Client {
	return &Client{primary: primary, fallback: fallback}
}

func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	if resp, err := c.primary.Generate(ctx, prompt); err == nil {
		return resp, nil
	}
	return c.fallback.Generate(ctx, prompt)
}
