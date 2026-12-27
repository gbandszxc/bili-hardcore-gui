package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
)

// Only explicit text fields from the configured Chat Completions service
// are eligible for display. Never append these to the answer or history.
type chatMessage struct {
	Content          string          `json:"content"`
	ReasoningContent json.RawMessage `json:"reasoning_content,omitempty"`
	Reasoning        json.RawMessage `json:"reasoning,omitempty"`
	Summary          json.RawMessage `json:"reasoning_summary,omitempty"`
}

func (m chatMessage) thought() string {
	for _, raw := range []json.RawMessage{m.Summary, m.ReasoningContent, m.Reasoning} {
		var text string
		if len(raw) > 0 && json.Unmarshal(raw, &text) == nil && text != "" {
			return text
		}
	}
	return ""
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	Delta        chatMessage `json:"delta"`
	FinishReason string      `json:"finish_reason"`
}
type chatReply struct {
	Choices []chatChoice    `json:"choices"`
	Usage   json.RawMessage `json:"usage"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func oneLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, text)
	line := []rune(strings.Join(strings.Fields(text), " "))
	if len(line) > 64 {
		return "…" + string(line[len(line)-64:])
	}
	return string(line)
}

// SSE frames carry deltas, not complete choices. A truncated response must
// never turn a partially received digit into a submitted answer.
func readStream(ctx context.Context, src io.Reader, preview func(string)) ([]byte, error) {
	scanner := bufio.NewScanner(src)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var result chatChoice
	var usage json.RawMessage
	var answer strings.Builder
	var last time.Time
	var tail, shown string
	var done bool
	publish := func() {
		line := oneLine(tail)
		if line != "" && line != shown {
			preview(line)
			shown = line
			last = time.Now()
		}
	}
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := bytes.TrimSpace(bytes.TrimPrefix(scanner.Bytes(), []byte("\xef\xbb\xbf")))
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		data := bytes.TrimSpace(line[5:])
		if bytes.Equal(data, []byte("[DONE]")) {
			done = true
			break
		}
		if len(data) == 0 {
			continue
		}
		var frame chatReply
		if json.Unmarshal(data, &frame) != nil || len(frame.Error) > 0 && string(frame.Error) != "null" {
			return nil, errors.New("模型流式响应异常，已停止提交")
		}
		if len(frame.Usage) > 0 {
			usage = frame.Usage
		}
		for _, ch := range frame.Choices {
			if ch.Index != 0 {
				continue
			}
			if ch.FinishReason != "" {
				result.FinishReason = ch.FinishReason
			}
			if text := ch.Delta.thought(); text != "" {
				// Keep a bounded rolling window and throttle redraws, even for fast gateways.
				runes := []rune(tail + text)
				tail = string(runes[max(0, len(runes)-96):])
				if time.Since(last) >= 80*time.Millisecond {
					publish()
				}
			}
			answer.WriteString(ch.Delta.Content)
			if answer.Len() > 64<<10 {
				return nil, errors.New("模型选项过长，已停止提交")
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, networkError(ctx, err)
	}
	if !done && result.FinishReason == "" {
		return nil, errors.New("模型响应中断，已停止提交")
	}
	publish()
	result.Message.Content = answer.String()
	return json.Marshal(chatReply{Choices: []chatChoice{result}, Usage: usage})
}
