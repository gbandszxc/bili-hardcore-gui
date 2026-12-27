package core

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"bili-hardcore-gui/internal/llm"
)

// Save only aggregate results, not prompts, previews, endpoints or credentials.
type ReplayReport struct {
	Sample   [32]byte
	Model    string
	Thinking string
	At       time.Time
	Stats    ReplayStats
}

type reports struct {
	MID  string
	Runs []ReplayReport
}

func (s ReplaySet) sample(categories []string) [32]byte {
	b, _ := json.Marshal(struct {
		Entries    []Entry
		Categories []string
	}{s.entries, categories})
	return sha256.Sum256(b)
}

func (e *Engine) readReports() ([]ReplayReport, error) {
	data, err := os.ReadFile(filepath.Join(e.Dir, "replays.bin"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := protect(data, false)
	if err != nil {
		return nil, err
	}
	var r reports
	if err = json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if r.MID != e.Auth.MID {
		return nil, nil
	}
	return r.Runs, nil
}

func (e *Engine) ReplayReports(s ReplaySet) ([]ReplayReport, error) {
	runs, err := e.readReports()
	if err != nil {
		return nil, err
	}
	id := s.sample(e.Categories)
	var matches []ReplayReport
	for _, r := range runs {
		if r.Sample == id {
			matches = append(matches, r)
		}
	}
	return matches, nil
}

func (e *Engine) SaveReplay(s ReplaySet, cfg llm.Config, stats ReplayStats) error {
	if stats.Completed < 1 || stats.Completed > len(s.entries) {
		return errors.New("模拟题数无效")
	}
	release, err := lockFile(e.Dir, "replay.lock")
	if err != nil {
		return err
	}
	defer release()
	runs, err := e.readReports()
	if err != nil {
		return err
	}
	// Interrupted runs can only be compared to the prefix actually answered.
	s.entries = s.entries[:stats.Completed]
	effort := "off"
	if cfg.EnableThinking {
		effort = cfg.ReasoningEffort
		if effort == "" {
			effort = "high"
		}
	}
	r := ReplayReport{Sample: s.sample(e.Categories), Model: cfg.Model, Thinking: effort, At: time.Now(), Stats: stats}
	return e.save("replays", reports{e.Auth.MID, append([]ReplayReport{r}, runs[:min(len(runs), 49)]...)})
}
