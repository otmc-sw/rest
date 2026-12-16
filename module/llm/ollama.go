/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
)

// OllamaProvider talks to a local Ollama server's /api/generate endpoint.
type OllamaProvider struct {
	url   string
	model string
}

type ollamaRequest struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Stream     bool   `json:"stream"`
	NumPredict int    `json:"num_predict"`
}

type ollamaResponse struct {
	Response string `json:"response"`
}

func NewOllama(url string, model string) *OllamaProvider {
	return &OllamaProvider{
		url:   url,
		model: model,
	}
}

func (o *OllamaProvider) Generate(ctx context.Context, prompt string) (string, error) {

	reqBody := ollamaRequest{
		Model:      o.model,
		Prompt:     prompt,
		Stream:     false,
		NumPredict: -1,
	}

	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequestWithContext(
		ctx,
		"POST",
		o.url+"/api/generate",
		bytes.NewBuffer(body),
	)

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}

	resp, err := client.Do(req)

	if err != nil {
		return "", err
	}

	defer resp.Body.Close()

	var result ollamaResponse

	err = json.NewDecoder(resp.Body).Decode(&result)

	if err != nil {
		return "", err
	}

	return result.Response, nil
}
