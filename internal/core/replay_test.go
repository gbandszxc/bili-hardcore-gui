package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func replayFixture() []Entry {
	return []Entry{
		{Num: 1, Question: "历史选择题", Options: []string{"甲", "乙"}, Answer: "乙", Choice: 2, Correct: true, Score: 1},
		{Num: 2, Question: "历史简答题", Answer: "New York", Correct: true, Score: 2},
		{Num: 3, Question: "旧错题", Answer: "旧答案", Correct: false, Score: 2},
		{Num: 4, Question: "带符号的温度", Answer: "-1.5 °C", Correct: true, Score: 3},
	}
}

func mustReplay(t *testing.T, entries []Entry, offset, limit int) ReplaySet {
	t.Helper()
	s, err := NewReplay(entries, offset, limit)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReplayRangeAndValidation(t *testing.T) {
	entries := replayFixture()
	for _, bounds := range [][2]int{{-1, 1}, {4, 1}, {0, -1}, {0, 0}, {0, 101}} {
		if _, err := NewReplay(entries, bounds[0], bounds[1]); err == nil {
			t.Errorf("accepted invalid bounds %v", bounds)
		}
	}
	if _, err := NewReplay(nil, 0, 1); err == nil {
		t.Fatal("accepted empty history")
	}
	for _, invalid := range []Entry{
		{Question: " "},
		{Question: "missing options", Options: []string{"a"}, Choice: 1, Answer: "a"},
		{Question: "missing index", Options: []string{"a", "b"}, Answer: "a"},
		{Question: "index out of bounds", Options: []string{"a", "b"}, Choice: 3, Answer: "a"},
		{Question: "mismatched option", Options: []string{"a", "b"}, Choice: 2, Answer: "a"},
	} {
		if _, err := NewReplay([]Entry{invalid}, 0, 1); err == nil {
			t.Errorf("accepted %v", invalid)
		}
	}
	s := mustReplay(t, entries, 1, 100)
	if s.Total != 3 || s.Free != 3 || s.Choice != 0 || s.Unscored != 1 || s.entries[0].Num != 2 {
		t.Fatalf("bad slice %+v", s)
	}
}

func TestReplayMixedModesWithoutMutations(t *testing.T) {
	answers := []string{"2", "new   YORK。", "旧答案", "1.5 °C"}
	calls := 0
	e := mockEngine(t, func(r *http.Request) string {
		if r.URL.Host != "model.invalid" || r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost || calls >= len(answers) {
			t.Fatal("replay contacted unexpected service or submitted an answer")
		}
		var payload struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 1 {
			t.Fatal("invalid model request")
		}
		prompt := payload.Messages[0].Content
		if !strings.Contains(prompt, "文史") || strings.Contains(prompt, "旧答案") || strings.Contains(prompt, "New York") || strings.Contains(prompt, "-1.5") {
			t.Fatal("missing category or leaked reference")
		}
		answer := answers[calls]
		calls++
		return fmt.Sprintf(`{"choices":[{"message":{"content":%q,"reasoning_summary":"一次预览"}}]}`, answer)
	})
	e.Categories = []string{"文史"}
	e.History = replayFixture()
	e.Config.EnableThinking = true
	if err := e.saveHistory(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.Dir, "history.bin")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := mustReplay(t, e.History, 0, 100)
	if s.Choice != 1 || s.Free != 3 || s.Unscored != 1 {
		t.Fatal("sample plan mismatch")
	}
	var items []ReplayItem
	var begins []int
	var previews int
	stats, err := s.Run(t.Context(), e.Config, e.Categories, ReplayEvents{
		Begin: func(entry Entry) { begins = append(begins, entry.Num) },
		Preview: func(line string) {
			if line != "一次预览" {
				t.Fatal("unexpected preview")
			}
			previews++
		},
		Answer: func(item ReplayItem) error { items = append(items, item); return nil },
	})
	if err != nil || calls != 4 || len(items) != 4 || previews != 4 || !reflect.DeepEqual(begins, []int{1, 2, 3, 4}) {
		t.Fatalf("event sequence mismatch: %v", err)
	}
	if items[0].Mode != "choice" || items[0].Answer != "乙" || items[1].Mode != "free" || items[1].Reference != "New York" || items[2].Correct != nil || items[2].Reference != "" {
		t.Fatalf("bad replay items %v", items)
	}
	for i, want := range map[int]bool{0: true, 1: true, 3: false} {
		if items[i].Correct == nil || *items[i].Correct != want {
			t.Fatalf("incorrect match at %d", i)
		}
	}
	if stats.Completed != 4 || stats.Scored != 3 || stats.Correct != 2 || stats.ChoiceScored != 1 || stats.ChoiceCorrect != 1 || stats.FreeScored != 2 || stats.FreeCorrect != 1 || stats.Accuracy == nil || *stats.Accuracy != 200.0/3.0 {
		t.Fatalf("wrong aggregate %+v", stats)
	}
	if err := e.SaveReplay(s, e.Config, stats); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || !reflect.DeepEqual(e.History, replayFixture()) {
		t.Fatal("history changed during replay")
	}
	encrypted, err := os.ReadFile(filepath.Join(e.Dir, "replays.bin"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := protect(encrypted, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"一次预览", "旧答案", "历史选择题", e.Config.BaseURL, e.Config.APIKey} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("sensitive details included in aggregate")
		}
	}
}

func TestReplayCancelled(t *testing.T) {
	calls := 0
	e := mockEngine(t, func(r *http.Request) string {
		if r.URL.Host != "model.invalid" {
			t.Fatal("unexpected request")
		}
		calls++
		return `{"choices":[{"message":{"content":"2"}}]}`
	})
	s := mustReplay(t, replayFixture(), 0, 4)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stats, err := s.Run(ctx, e.Config, nil, ReplayEvents{Answer: func(ReplayItem) error { cancel(); return nil }})
	if !errors.Is(err, context.Canceled) || stats.Completed != 1 || calls != 1 {
		t.Fatalf("cancellation lost partial result %v %+v", err, stats)
	}
	stats, err = s.Run(ctx, e.Config, nil, ReplayEvents{})
	if !errors.Is(err, context.Canceled) || stats.Completed != 0 || calls != 1 {
		t.Fatal("started canceled request")
	}
}

func TestReplayTimingAndUnscored(t *testing.T) {
	var stats ReplayStats
	stats.Add(ReplayItem{Mode: "choice", ElapsedMS: 10})
	if stats.Accuracy != nil || stats.Scored != 0 || stats.Completed != 1 {
		t.Fatal("unknown reference counted as wrong")
	}
	no := false
	stats.Add(ReplayItem{Mode: "free", ElapsedMS: 11, Correct: &no})
	if stats.TotalMS != 21 || stats.AverageMS != 11 || stats.Accuracy == nil || *stats.Accuracy != 0 {
		t.Fatalf("incorrect timing or zero accuracy %+v", stats)
	}
}

func TestReplayComparisonIsolation(t *testing.T) {
	e := mockEngine(t, func(*http.Request) string { t.Fatal("network during comparison"); return "" })
	e.Auth.MID = "first"
	e.Categories = []string{"文史"}
	entries := replayFixture()
	full := mustReplay(t, entries, 0, 4)
	prefix := mustReplay(t, entries, 0, 2)
	for _, n := range []int{0, 5} {
		if err := e.SaveReplay(full, e.Config, ReplayStats{Completed: n}); err == nil {
			t.Errorf("accepted invalid count %d", n)
		}
	}
	for _, model := range []string{"first-model", "second-model"} {
		e.Config.Model = model
		if err := e.SaveReplay(full, e.Config, ReplayStats{Completed: 2}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(s ReplaySet, want int) {
		t.Helper()
		reports, err := e.ReplayReports(s)
		if err != nil || len(reports) != want {
			t.Fatalf("expected %d valid comparisons, got %d, %v", want, len(reports), err)
		}
		if want == 2 && (reports[0].Model != "second-model" || reports[1].Model != "first-model") {
			t.Fatal("newest comparison must come first")
		}
	}
	check(full, 0)
	check(prefix, 2)
	check(mustReplay(t, entries, 1, 2), 0)
	changed := replayFixture()
	changed[0].Options[0] = "新选项"
	check(mustReplay(t, changed, 0, 2), 0)
	e.Categories = []string{"知识"}
	check(prefix, 0)
	e.Categories = []string{"文史"}
	e.Auth.MID = "other"
	check(prefix, 0)
}
