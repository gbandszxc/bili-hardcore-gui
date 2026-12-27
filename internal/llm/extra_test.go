package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtraValidation(t *testing.T) {
	c := Config{BaseURL: "localhost:1111", APIKey: "private-secret", Model: "mock"}
	for _, raw := range []string{
		"null", "[]", "3", "{}{}", "{private-secret",
		`{"mOdel":"other"}`, `{"mess\u0061ges":[]}`, `{"stream":true}`,
		`{"options":[{"X-API-Key":"sk"}]}`, `{"extra_headers":{"Authorization":"auth"}}`,
		`{"tools":[]}`, `{"callback_url":"somewhere"}`, `{"extra_body":{"foo":"abc"}}`,
		`{"metadata":{"x":"Bearer private-secret"}}`, `{"max_tokens":1,"max_completion_tokens":2}`,
	} {
		c.ExtraJSON = raw
		if err := Validate(c); err == nil || strings.Contains(err.Error(), "private-secret") {
			t.Fatal("invalid config or error disclosure")
		}
		if _, err := payload(c, "localhost", "prompt"); err == nil {
			t.Fatal("unsafe parameters sent")
		}
	}
	c.ExtraJSON = `{"temperature":0.2,"max_completion_tokens":456,"reasoning_effort":"low","seed":9223372036854775807}`
	c.EnableThinking = true
	if err := Validate(c); err != nil {
		t.Fatal(err)
	}
	raw, err := payload(c, "api.deepseek.com", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if strings.Contains(body, `"max_tokens"`) {
		t.Fatal("duplicate token limits")
	}
	for _, want := range []string{`"max_completion_tokens":456`, `"reasoning_effort":"low"`, `"temperature":0.2`, `"seed":9223372036854775807`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestEffortByProvider(t *testing.T) {
	for _, tc := range []struct{ host, level, effort, thinking string }{
		{"api.deepseek.com", "off", "", "disabled"},
		{"api.deepseek.com", "medium", "high", "enabled"},
		{"api.deepseek.com", "max", "max", "enabled"},
		{"api.openai.com", "max", "xhigh", ""},
		{"api.x.ai", "max", "xhigh", ""},
		{"localhost", "medium", "medium", ""},
		{"gateway.invalid", "max", "max", ""},
	} {
		cfg := Config{ExtraJSON: `{"reasoning_effort":"low"}`}.WithThinking(tc.level)
		data, err := payload(cfg, tc.host, "p")
		var body struct {
			Effort   string `json:"reasoning_effort"`
			Thinking struct{ Type string }
		}
		if err != nil || json.Unmarshal(data, &body) != nil || body.Effort != tc.effort || body.Thinking.Type != tc.thinking {
			t.Errorf("%v got %s", tc, data)
		}
	}
}

func TestAnswerProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["temperature"] != 0.4 || body["reasoning_effort"] != "low" || body["stream"] != false {
			t.Error("missing extra fields")
		}
		io.WriteString(w, `{"usage":{"completion_tokens_details":{"reasoning_tokens":47}},"choices":[{"message":{"content":"1","reasoning_content":"private"}}]}`)
	}))
	defer server.Close()
	var events []string
	config := Config{BaseURL: server.URL, Model: "test", EnableThinking: true, ReasoningEffort: "low", ExtraJSON: `{"temperature":0.4}`}
	idx, err := AnswerWithProgress(t.Context(), config, "private", []string{"甲", "乙"}, nil, func(s string) { events = append(events, s) })
	if idx != 0 || err != nil {
		t.Fatal(idx, err)
	}
	if len(events) != 2 || strings.Contains(strings.Join(events, ""), "private") || !strings.Contains(events[1], "47") {
		t.Fatal("bad progress")
	}
}
