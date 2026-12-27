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

func TestFreeAnswer(t *testing.T) {
	for _, stream := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Messages []struct{ Content string }
				Stream   bool
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Stream != stream || len(req.Messages) != 1 {
				t.Error("unexpected request")
				return
			}
			p := req.Messages[0].Content
			if !strings.Contains(p, "只返回答案原文") || !strings.HasSuffix(p, "分区：知识、文史\n题目：四川省会是哪里？") || strings.Contains(p, "成都") {
				t.Error("unexpected question context")
			}
			if stream {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_summary":"示例"}}]}

data: {"choices":[{"delta":{"content":"成"}}]}

data: {"choices":[{"delta":{"content":"都"},"finish_reason":"stop"}]}

data: [DONE]

`)
			} else {
				io.WriteString(w, `{"choices":[{"message":{"content":" 成都\n","reasoning_summary":"示例"}}]}`)
			}
		}))
		cfg := Config{BaseURL: server.URL, Model: "mock", EnableThinking: stream}
		var stage, preview string
		text, err := FreeAnswer(t.Context(), cfg, "四川省会是哪里？", []string{"知识", "文史"}, func(s string) { stage = s }, func(s string) { preview = s })
		server.Close()
		if err != nil || text != "成都" || stage != "正在校验答案" || stream && preview != "示例" || !stream && preview != "" {
			t.Fatal(text, err, stage, preview)
		}
	}
}

func TestFreeAnswerInvalidReplies(t *testing.T) {
	for _, data := range []string{
		`{"choices":[{"message":{"content":" "}}]}`,
		`{"choices":[{"message":{"content":"成"},"finish_reason":"length"}]}`,
		`data: {"choices":[{"delta":{"content":"成"}}]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(data, "data:") {
				w.Header().Set("Content-Type", "text/event-stream")
			}
			io.WriteString(w, data)
		}))
		cfg := Config{BaseURL: server.URL, Model: "test", EnableThinking: true}
		text, err := FreeAnswer(t.Context(), cfg, "题目", nil, nil, func(string) {})
		server.Close()
		if err == nil || text != "" {
			t.Fatal("accepted incomplete reply")
		}
	}
}

func TestFreeAnswerCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := Config{BaseURL: "localhost:1234", Model: "test"}
	if _, err := FreeAnswer(ctx, cfg, "题目", nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := FreeAnswer(t.Context(), cfg, "  ", nil, nil, nil); err == nil {
		t.Fatal("accepted blank question")
	}
}
