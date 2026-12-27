package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"bili-hardcore-gui/internal/core"
	"bili-hardcore-gui/internal/llm"
)

func TestReplayFlags(t *testing.T) {
	o, err := parse([]string{"replay"})
	if err != nil || o.limit != 10 || o.offset != 0 || o.dryRun || o.preview {
		t.Fatalf("wrong defaults: %+v %v", o, err)
	}
	for _, args := range []string{"--limit 0", "--limit 101", "--offset -1", "--url=", "--model=", "--thinking=", "--thinking weird", "--url 127.0.0.1", "--url https://remote.invalid --model a", "--url http://localhost@remote.invalid --model a", "--url https://localhost/?key=secret --model a"} {
		if _, err := parse(strings.Fields("replay " + args)); err == nil {
			t.Fatalf("accepted %s", args)
		}
	}
	for _, level := range []string{"off", "low", "medium", "high", "max"} {
		o, err := parse(strings.Fields("replay --url [::1]:3000 --model test --limit 100 --offset 1 --preview --thinking " + level))
		if err != nil || !o.preview || o.thinking != level {
			t.Fatalf("replay flags %s: %v", level, err)
		}
		cfg := replayConfig(llm.Config{APIKey: "private", ExtraJSON: `{"temperature":0}`}, o)
		if cfg.EnableThinking != (level != "off") || cfg.APIKey != "" || cfg.ExtraJSON != "" {
			t.Fatal("unsafe override")
		}
	}
	cfg := replayConfig(llm.Config{EnableThinking: true, ExtraJSON: `{"temperature":0,"reasoning_effort":"high"}`}, options{thinking: "off"})
	if cfg.EnableThinking || cfg.ExtraJSON != `{"temperature":0}` {
		t.Fatal("did not respect explicit thinking override")
	}
}

func TestReplayOffline(t *testing.T) {
	// Keep every model request in memory and reject any Bilibili request.
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) string {
		if r.URL.Host != "localhost:8080" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected network destination or saved credentials")
		}
		var args struct {
			Model  string
			Effort string `json:"reasoning_effort"`
			Stream bool
		}
		if json.NewDecoder(r.Body).Decode(&args) != nil || args.Model != "local" || args.Effort != "high" || !args.Stream {
			t.Fatal("model request settings mismatch")
		}
		calls++
		if calls == 2 {
			return `{"choices":[]}`
		}
		return `{"choices":[{"message":{"content":"乙","reasoning_summary":"模型\n预览"}}]}`
	})
	saved := llm.Config{BaseURL: "https://remote.invalid", Model: "saved", APIKey: "private-key"}
	history := []core.Entry{
		{Num: 1, Question: "跳过", Answer: "甲", Correct: true},
		{Num: 2, Question: "题甲", Answer: "乙", Correct: true},
		{Num: 3, Question: "题乙", Answer: "丙", Correct: false},
	}
	var buf bytes.Buffer
	c := cli{Engine: &core.Engine{Dir: t.TempDir(), Config: saved, History: history}, out: json.NewEncoder(&buf)}
	invoke := func(flags string, wantErr bool) []output {
		t.Helper()
		o, err := parse(strings.Fields("replay --offset 1 --limit 2 --model local --url localhost:8080 --thinking high --preview " + flags))
		if err != nil {
			t.Fatal(err)
		}
		buf.Reset()
		if err := c.dispatch(t.Context(), o); (err != nil) != wantErr {
			t.Fatalf("unexpected result %v", err)
		}
		if strings.Contains(buf.String(), saved.APIKey) || c.Config != saved {
			t.Fatal("saved profile leaked or changed")
		}
		var msgs []output
		for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
			var m output
			if err := json.Unmarshal(line, &m); err != nil {
				t.Fatal(err)
			}
			msgs = append(msgs, m)
		}
		return msgs
	}
	dry := invoke("--dry-run", false)
	if len(dry) != 1 || dry[0].Status != "replay_plan" || calls != 0 {
		t.Fatal("dry-run sent traffic")
	}
	msgs := invoke("", true)
	prefix, err := core.NewReplay(history, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	reports, err := c.ReplayReports(prefix)
	if err != nil || len(reports) != 1 || reports[0].Stats.Completed != 1 || reports[0].Thinking != "high" || reports[0].Model != "local" {
		t.Fatalf("partial report not available for comparison: %v", err)
	}
	var statuses []string
	for _, m := range msgs {
		statuses = append(statuses, m.Status)
	}
	if !reflect.DeepEqual(statuses, []string{"replay_started", "replay_preview", "replay_answer", "replay_finished"}) || calls != 2 {
		t.Fatalf("wrong events: %v", statuses)
	}
	plan := msgs[0].Data.(map[string]any)
	if plan["model"] != "local" || plan["thinking"] != "high" || plan["samples"].(map[string]any)["total"] != float64(2) {
		t.Fatal("bad replay plan")
	}
	if msgs[1].Data.(map[string]any)["text"] != "模型 预览" || msgs[3].Data.(map[string]any)["completed"] != float64(1) {
		t.Fatalf("missing preview or partial stats: %s", buf.String())
	}
}

func TestReplaySuccessfulWithWarning(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) string {
		if r.URL.Host != "model.invalid" || r.Header.Get("Authorization") != "Bearer private-key" {
			t.Fatal("incorrect model destination")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["stream"] != false {
			t.Fatal("unexpected model request")
		}
		calls++
		return `{"choices":[{"message":{"content":"2","reasoning_summary":"not-shown"}}]}`
	})
	var buf bytes.Buffer
	c := cli{Engine: &core.Engine{
		Dir:     t.TempDir() + "/missing",
		Config:  llm.Config{BaseURL: "https://model.invalid", Model: "saved", APIKey: "private-key"},
		History: []core.Entry{{Num: 7, Question: "选择乙", Options: []string{"甲", "乙"}, Choice: 2, Answer: "乙", Correct: true}},
	}, out: json.NewEncoder(&buf)}
	o, err := parse([]string{"replay"})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.dispatch(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || strings.Contains(buf.String(), "not-shown") || strings.Contains(buf.String(), "private-key") {
		t.Fatal("unexpected model calls or output")
	}
	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	if len(lines) != 4 {
		t.Fatalf("unexpected output %s", buf.String())
	}
	for i, status := range []string{"replay_started", "replay_answer", "warning", "replay_finished"} {
		var event output
		if json.Unmarshal(lines[i], &event) != nil || event.Status != status {
			t.Fatal("event mismatch")
		}
		if status == "replay_finished" && event.Data.(map[string]any)["correct"] != float64(1) {
			t.Fatal("missing final score")
		}
	}
}
