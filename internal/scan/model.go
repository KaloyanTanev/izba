// Package scan reads wine labels with an AI model, validates what comes back
// and proposes a place for the wine.
package scan

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const requestTimeout = 60 * time.Second

// Image is one uploaded label photo.
type Image struct {
	Data      []byte
	MediaType string
}

// Model turns label photos into the raw tool input JSON.
type Model interface {
	Extract(ctx context.Context, imgs []Image) (json.RawMessage, error)
}

// ErrBadResponse means the model answered without usable tool output.
var ErrBadResponse = errors.New("scan: unreadable model response")

// StatusError is an HTTP error answer from the AI service.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("AI service returned HTTP %d", e.Code) }

// anthropicModel calls the Anthropic Messages API over plain HTTP; one
// request needs no SDK.
type anthropicModel struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

// NewAnthropic returns a Model backed by the Anthropic Messages API. It makes
// exactly one request per Extract (no retries).
func NewAnthropic(apiKey, model string) Model {
	return &anthropicModel{apiKey: apiKey, model: model, baseURL: "https://api.anthropic.com", client: http.DefaultClient}
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type imageBlock struct {
	Type   string `json:"type"`
	Source struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
	} `json:"source"`
}

type message struct {
	Role    string `json:"role"`
	Content []any  `json:"content"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type toolChoice struct {
	Type string `json:"type"`
}

type messageRequest struct {
	Model      string      `json:"model"`
	MaxTokens  int         `json:"max_tokens"`
	System     []textBlock `json:"system"`
	Messages   []message   `json:"messages"`
	Tools      []tool      `json:"tools"`
	ToolChoice toolChoice  `json:"tool_choice"`
}

// buildParams assembles the request: the images (in the order given), then the
// prompt, with the record_wine tool offered under tool_choice auto and a system
// line telling the model to call it. Current models reject a forced tool_choice,
// and structured outputs cap a schema at 24 optional fields (this one has ~29).
func buildParams(model string, imgs []Image) messageRequest {
	content := make([]any, 0, len(imgs)+1)
	for _, img := range imgs {
		b := imageBlock{Type: "image"}
		b.Source.Type, b.Source.MediaType = "base64", img.MediaType
		b.Source.Data = base64.StdEncoding.EncodeToString(img.Data)
		content = append(content, b)
	}
	content = append(content, textBlock{Type: "text", Text: prompt})

	return messageRequest{
		Model:     model,
		MaxTokens: 4096,
		System:    []textBlock{{Type: "text", Text: systemPrompt}},
		Messages:  []message{{Role: "user", Content: content}},
		Tools: []tool{{
			Name:        toolName,
			Description: "Record the details read from the wine bottle labels.",
			InputSchema: map[string]any{"type": "object", "properties": schema()["properties"]},
		}},
		ToolChoice: toolChoice{Type: "auto"},
	}
}

func (m *anthropicModel) Extract(ctx context.Context, imgs []Image) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	body, err := json.Marshal(buildParams(m.model, imgs))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", m.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	res, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		slog.Warn("scan: AI API error", "status", res.StatusCode, "message", apiErrorMessage(raw))
		return nil, &StatusError{Code: res.StatusCode}
	}
	var msg struct {
		Content []struct {
			Type  string          `json:"type"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return nil, ErrBadResponse
	}
	for _, block := range msg.Content {
		if block.Type == "tool_use" && block.Name == toolName && len(block.Input) > 0 {
			return block.Input, nil
		}
	}
	return nil, ErrBadResponse
}

// apiErrorMessage extracts error.message from the API's JSON error body,
// falling back to the start of the body.
func apiErrorMessage(raw []byte) string {
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &body) == nil && body.Error.Message != "" {
		return body.Error.Message
	}
	return string(raw[:min(len(raw), 200)])
}
