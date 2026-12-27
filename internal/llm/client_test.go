package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLegacyConfig(t *testing.T) {
	var c Config
	err := json.Unmarshal([]byte(`{"base_url":"https://api.deepseek.com/v1/chat/completions","model":"deepseek-flash","api_key":"mock","enable_thinking":true,"enable_fast_mode":true,"reasoning_effort":"max"}`), &c)
	if err != nil || !c.EnableFastMode || c.APIKey != "mock" {
		t.Fatal("legacy config decode failed")
	}
	u, err := endpoint(c)
	if err != nil || u.String() != c.BaseURL {
		t.Fatal("invalid URL")
	}
	raw, err := payload(c, u.Hostname(), "question")
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, token := range []string{`"thinking":{"type":"enabled"}`, `"reasoning_effort":"max"`, `"max_tokens":4096`, `"model":"deepseek-flash"`} {
		if !strings.Contains(body, token) {
			t.Errorf("missing %s", token)
		}
	}
	c.EnableThinking = false
	raw, err = payload(c, u.Hostname(), "question")
	if err != nil {
		t.Fatal(err)
	}
	body = string(raw)
	if !strings.Contains(body, `"thinking":{"type":"disabled"}`) || strings.Contains(body, "reasoning_effort") {
		t.Error("bad thinking flags")
	}
}

func TestConnectionAndAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock" {
			t.Error("no bearer token")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			io.WriteString(w, `{"data":[{"id":"deepseek-flash"}]}`)
		case "POST /v1/chat/completions":
			b, _ := io.ReadAll(r.Body)
			for _, part := range []string{"知识", "问题", "2. 乙"} {
				if !strings.Contains(string(b), part) {
					t.Errorf("missing prompt content %s", part)
				}
			}
			io.WriteString(w, `{"choices":[{"message":{"reasoning_content":"1","content":"回答：2"},"finish_reason":"stop"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, suffix := range []string{"", "/v1/", "/v1/chat/completions"} {
		c := Config{BaseURL: server.URL + suffix, APIKey: "mock", Model: "deepseek-flash"}
		if err := TestConnection(t.Context(), c); err != nil {
			t.Fatal(err)
		}
		got, err := Answer(t.Context(), c, "问题", []string{"甲", "乙"}, []string{"知识"})
		if err != nil || got != 1 {
			t.Fatalf("index=%d, err=%v", got, err)
		}
		c.Model = "missing"
		if err := TestConnection(t.Context(), c); err == nil {
			t.Fatal("missing model")
		}
	}
}

func TestRedactionAndCancellation(t *testing.T) {
	for _, status := range []int{200, 301, 401, 429, 504} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/secret")
			w.WriteHeader(status)
			io.WriteString(w, "<html>secret</html>")
		}))
		c := Config{BaseURL: server.URL + "/secret", APIKey: "secret", Model: "test"}
		err := TestConnection(t.Context(), c)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("error not redacted: %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err = TestConnection(ctx, c); !errors.Is(err, context.Canceled) {
			t.Error("cancellation ignored")
		}
		server.Close()
	}
}

func TestChoices(t *testing.T) {
	for input, want := range map[string]int{"1": 0, " 4。": 3, "答案：B": 1, "3 或 2": -1, "-1": -1, "错误 401": -1, "5": -1, "": -1} {
		got, err := parseChoice(input, 4)
		if got != want || (err != nil) != (want < 0) {
			t.Errorf("%q got %d, %v", input, got, err)
		}
	}
}

func TestGatewayEndpoints(t *testing.T) {
	for _, tc := range []struct{ url, prefix string }{
		{"127.0.0.1:9090", "http://127.0.0.1:9090/v1"},
		{"localhost:8888/v1/", "http://localhost:8888/v1"},
		{"http://[::1]:1234/models", "http://[::1]:1234"},
		{"https://model.invalid", "https://model.invalid/v1"},
		{"https://model.invalid/gateway/v1/models/", "https://model.invalid/gateway/v1"},
		{"https://model.invalid/api/team%2Fname/chat/completions", "https://model.invalid/api/team%2Fname"},
		{"https://model.invalid/openai", "https://model.invalid/openai"},
		{"https://model.invalid/chat/completions", "https://model.invalid"},
	} {
		for _, method := range []string{"/models", "/chat/completions"} {
			u, err := serviceURL(Config{BaseURL: tc.url}, method)
			if err != nil || u.String() != tc.prefix+method {
				t.Errorf("%s => %v, %v", tc.url, u, err)
			}
		}
	}
	for _, address := range []string{"localhost.evil.invalid:9999", "localhost:1234@evil.invalid", "http://192.168.0.1", "http://model.invalid", "https://model.invalid/?key=hidden", "https://user:pwd@model.invalid"} {
		if _, err := serviceURL(Config{BaseURL: address}, "/models"); err == nil {
			t.Errorf("unsafe address: %s", address)
		}
	}
}

func TestGatewayModelsAndAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected authorization")
		}
		switch r.URL.Path {
		case "/magpie/v1/models":
			io.WriteString(w, `{"data":[{"id":"  grok-local  "},{"id":"model-2"},{"id":"grok-local"},{"id":" "},{"id":"invalid\ntext"}]}`)
		case "/magpie/v1/chat/completions":
			var data map[string]any
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			if len(data) != 3 || data["model"] != "grok-local" || data["stream"] != false || data["messages"] == nil {
				t.Error("gateway received provider parameters")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"2"}}]}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	cfg := Config{BaseURL: strings.TrimPrefix(server.URL, "http://") + "/magpie/v1/models"}
	ids, err := ListModels(t.Context(), cfg)
	if err != nil || strings.Join(ids, ",") != "grok-local,model-2" {
		t.Fatal(ids, err)
	}
	cfg.Model = "grok-local"
	cfg.EnableThinking = false
	idx, err := Answer(t.Context(), cfg, "问题", []string{"甲", "乙"}, nil)
	if err != nil || idx != 1 {
		t.Fatal(idx, err)
	}
}
