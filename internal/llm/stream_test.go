package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLivePreview(t *testing.T) {
	var events []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data struct{ Stream bool }
		if json.NewDecoder(r.Body).Decode(&data) != nil || !data.Stream {
			t.Error("missing stream request")
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_content":"示例文字 1\n"}}]}

data: {"choices":[{"delta":{"reasoning_content":"下一行"}}]}

data: {"choices":[{"delta":{"content":"2"},"finish_reason":"stop"}]}

data: [DONE]

`)
	}))
	defer server.Close()
	cfg := Config{BaseURL: server.URL, Model: "test", EnableThinking: true}
	idx, err := AnswerWithPreview(t.Context(), cfg, "?", []string{"甲", "乙"}, nil, nil, func(s string) { events = append(events, s) })
	if err != nil || idx != 1 || len(events) < 2 || events[len(events)-1] != "示例文字 1 下一行" {
		t.Fatal(idx, err, events)
	}
}

func TestGatewayJSONPreview(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var data struct{ Stream bool }
			if json.NewDecoder(r.Body).Decode(&data) != nil || data.Stream != enabled {
				t.Error("stream flag")
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"choices":[{"message":{"reasoning":"测试\n内容","content":"2"}}]}`)
		}))
		var line string
		cfg := Config{BaseURL: server.URL, Model: "test", EnableThinking: enabled}
		idx, err := AnswerWithPreview(t.Context(), cfg, "?", []string{"甲", "乙"}, nil, nil, func(s string) { line = s })
		server.Close()
		if idx != 1 || err != nil || enabled && line != "测试 内容" || !enabled && line != "" {
			t.Fatal(idx, err, line)
		}
	}
}

func TestRejectTruncatedStream(t *testing.T) {
	_, err := readStream(t.Context(), strings.NewReader(`data: {"choices":[{"delta":{"content":"2"}}]}`), func(string) {})
	if err == nil {
		t.Fatal("accepted incomplete answer")
	}
	if got := oneLine(strings.Repeat("旧", 200) + "\n最新"); !strings.HasSuffix(got, " 最新") || len([]rune(got)) > 65 {
		t.Fatal(got)
	}
}
