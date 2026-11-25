package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildParamsUsesAutoToolChoiceAndOrdersImages(t *testing.T) {
	p := buildParams("claude-sonnet-5-5", []Image{
		{Data: []byte("front"), MediaType: "image/jpeg"},
		{Data: []byte("back"), MediaType: "image/png"},
	})
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Model  string `json:"model"`
		System []struct {
			Text string `json:"text"`
		} `json:"system"`
		ToolChoice struct {
			Type string `json:"type"`
		} `json:"tool_choice"`
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]any `json:"properties"`
			} `json:"input_schema"`
		} `json:"tools"`
		OutputConfig json.RawMessage `json:"output_config"`
		Messages     []struct {
			Content []struct {
				Type   string `json:"type"`
				Source struct {
					MediaType string `json:"media_type"`
				} `json:"source"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.ToolChoice.Type != "auto" {
		t.Fatalf("tool_choice: %+v", got.ToolChoice)
	}
	if got.OutputConfig != nil {
		t.Fatalf("output_config must be absent: %s", got.OutputConfig)
	}
	if len(got.System) != 1 || !strings.Contains(got.System[0].Text, "record_wine tool exactly once") {
		t.Fatalf("system: %+v", got.System)
	}
	if len(got.Tools) != 1 || got.Tools[0].Name != "record_wine" {
		t.Fatalf("tools: %+v", got.Tools)
	}
	props := got.Tools[0].InputSchema.Properties
	for _, k := range []string{"name", "country", "type", "pairings", "tasting_notes", "drink_until"} {
		if _, ok := props[k]; !ok {
			t.Errorf("schema lacks %q", k)
		}
	}
	for _, k := range []string{"barcode", "location"} {
		if _, ok := props[k]; ok {
			t.Errorf("schema must not include %q", k)
		}
	}
	c := got.Messages[0].Content
	if len(c) != 3 || c[0].Type != "image" || c[0].Source.MediaType != "image/jpeg" ||
		c[1].Type != "image" || c[1].Source.MediaType != "image/png" || c[2].Type != "text" {
		t.Fatalf("content order: %+v", c)
	}
}

func TestSchemaEnumsMatchValidator(t *testing.T) {
	props := schema()["properties"].(map[string]any)
	enum := func(k string) []string { return props[k].(map[string]any)["enum"].([]string) }
	if len(enum("country")) < 200 {
		t.Errorf("country enum too small: %d", len(enum("country")))
	}
	// Every enum value the schema offers must survive Validate.
	for _, ty := range enum("type") {
		if f := Validate(json.RawMessage(`{"type":"` + ty + `"}`)); f.WineType == "" {
			t.Errorf("type %q rejected by Validate", ty)
		}
	}
	for _, sw := range enum("sweetness") {
		if f := Validate(json.RawMessage(`{"sweetness":"` + sw + `"}`)); f.Category == "" {
			t.Errorf("sweetness %q rejected by Validate", sw)
		}
	}
	for _, c := range enum("country") {
		if f := Validate(json.RawMessage(`{"country":"` + c + `"}`)); f.Country != c {
			t.Errorf("country %q rejected by Validate", c)
		}
	}
}

func stubModel(t *testing.T, status int, body string) Model {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &anthropicModel{apiKey: "k", model: "claude-sonnet-5-5", baseURL: srv.URL, client: srv.Client()}
}

func TestExtractReadsToolInput(t *testing.T) {
	m := stubModel(t, 200, `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn",`+
		`"content":[{"type":"tool_use","id":"t","name":"record_wine","input":{"name":"Barolo"}}],"usage":{"input_tokens":1,"output_tokens":1}}`)
	raw, err := m.Extract(context.Background(), nil)
	if err != nil || string(raw) != `{"name":"Barolo"}` {
		t.Fatalf("got %s, %v", raw, err)
	}
}

func TestExtractNoToolUseIsBadResponse(t *testing.T) {
	m := stubModel(t, 200, `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn",`+
		`"content":[{"type":"text","text":"sorry"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
	if _, err := m.Extract(context.Background(), nil); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("err = %v", err)
	}
}

func TestExtractAPIErrorLogsMessage(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	m := stubModel(t, 400, `{"type":"error","error":{"type":"invalid_request_error","message":"bad shape"}}`)
	_, err := m.Extract(context.Background(), nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 400 {
		t.Fatalf("err = %v", err)
	}
	if out := buf.String(); !strings.Contains(out, "bad shape") || !strings.Contains(out, "status=400") ||
		!strings.Contains(out, "level=WARN") {
		t.Fatalf("log = %q", out)
	}
}
