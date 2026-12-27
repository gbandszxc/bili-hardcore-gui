package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bili-hardcore-gui/internal/llm"
)

// ReplaySet deliberately has no account client or submission capability.
type ReplaySet struct {
	Total    int `json:"total"`
	Choice   int `json:"choice"`
	Free     int `json:"free"`
	Unscored int `json:"unscored"`
	entries  []Entry
}

func NewReplay(history []Entry, offset, limit int) (ReplaySet, error) {
	if len(history) == 0 {
		return ReplaySet{}, errors.New("没有可回放的本地答题记录")
	}
	if offset < 0 || offset >= len(history) || limit < 1 || limit > 100 {
		return ReplaySet{}, errors.New("起始位置超出记录范围，或题数不在 1 到 100 之间")
	}
	entries := history[offset:min(len(history), offset+limit)]
	s := ReplaySet{entries: entries, Total: len(entries)}
	for _, e := range entries {
		if strings.TrimSpace(e.Question) == "" {
			return ReplaySet{}, fmt.Errorf("第 %d 题缺少题干", e.Num)
		}
		if len(e.Options) > 0 {
			if len(e.Options) < 2 || len(e.Options) > 26 || e.Choice < 1 || e.Choice > len(e.Options) || e.Options[e.Choice-1] != e.Answer {
				return ReplaySet{}, fmt.Errorf("第 %d 题选项记录异常", e.Num)
			}
			s.Choice++
		} else {
			s.Free++
		}
		if !e.hasReference() {
			s.Unscored++
		}
	}
	return s, nil
}

func (e Entry) hasReference() bool {
	return e.Correct && strings.TrimSpace(e.Answer) != ""
}

type ReplayItem struct {
	Num       int    `json:"num"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	Reference string `json:"reference,omitempty"`
	Mode      string `json:"mode"`
	Correct   *bool  `json:"correct"`
	ElapsedMS int64  `json:"elapsed_ms"`
}

type ReplayStats struct {
	Completed     int      `json:"completed"`
	Scored        int      `json:"scored"`
	Correct       int      `json:"correct"`
	Accuracy      *float64 `json:"accuracy"`
	ChoiceScored  int      `json:"choice_scored"`
	ChoiceCorrect int      `json:"choice_correct"`
	FreeScored    int      `json:"free_scored"`
	FreeCorrect   int      `json:"free_correct"`
	TotalMS       int64    `json:"total_ms"`
	AverageMS     int64    `json:"average_ms"`
}

func (stats *ReplayStats) Add(item ReplayItem) {
	stats.Completed++
	stats.TotalMS += item.ElapsedMS
	stats.AverageMS = (stats.TotalMS + int64(stats.Completed)/2) / int64(stats.Completed)
	if item.Correct == nil {
		return
	}
	stats.Scored++
	if *item.Correct {
		stats.Correct++
	}
	if item.Mode == "choice" {
		stats.ChoiceScored++
		if *item.Correct {
			stats.ChoiceCorrect++
		}
	} else {
		stats.FreeScored++
		if *item.Correct {
			stats.FreeCorrect++
		}
	}
	pct := float64(stats.Correct) * 100 / float64(stats.Scored)
	stats.Accuracy = &pct
}

type ReplayEvents struct {
	Begin    func(Entry)
	Progress func(string)
	Preview  func(string)
	Answer   func(ReplayItem) error
}

func (s ReplaySet) Run(ctx context.Context, cfg llm.Config, categories []string, events ReplayEvents) (ReplayStats, error) {
	var stats ReplayStats
	for _, e := range s.entries {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if events.Begin != nil {
			events.Begin(e)
		}
		item := ReplayItem{Num: e.Num, Question: e.Question, Mode: "free"}
		start := time.Now()
		var match bool
		if len(e.Options) > 0 {
			idx, err := llm.AnswerWithPreview(ctx, cfg, e.Question, e.Options, categories, events.Progress, events.Preview)
			if err != nil {
				return stats, fmt.Errorf("第 %d 题：%w", e.Num, err)
			}
			item.Mode = "choice"
			item.Answer = e.Options[idx]
			match = idx+1 == e.Choice
		} else {
			text, err := llm.FreeAnswer(ctx, cfg, e.Question, categories, events.Progress, events.Preview)
			if err != nil {
				return stats, fmt.Errorf("第 %d 题：%w", e.Num, err)
			}
			item.Answer = text
			match = strings.EqualFold(normalize(text), normalize(e.Answer))
		}
		item.ElapsedMS = time.Since(start).Milliseconds()
		if e.hasReference() {
			item.Reference = e.Answer
			item.Correct = &match
		}
		stats.Add(item)
		if events.Answer != nil {
			if err := events.Answer(item); err != nil {
				return stats, err
			}
		}
	}
	return stats, nil
}

// Preserve signs, units, decimal points and meaningful word boundaries.
func normalize(text string) string {
	return strings.TrimRight(strings.Join(strings.Fields(text), " "), "。")
}
