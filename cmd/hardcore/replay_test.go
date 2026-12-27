package main

import (
	"testing"
	"time"

	"bili-hardcore-gui/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestReplayPage(t *testing.T) {
	a := fixture()
	a.senior = true
	a.config.BaseURL = magpieURL
	a.config.Model = "demo/example-flash"
	a.config.APIKey = "dummy"
	for i := range 100 {
		a.history = append(a.history, core.Entry{Num: i + 1, Question: "巴西的主要语言是什么？", Answer: "葡萄牙语", Correct: i != 8})
	}
	tt := ui.NewTester(a.view, 1080, 756)
	if err := tt.Click("模拟答题"); err != nil {
		t.Fatal(err)
	}
	if a.page != replayPage || !tt.HasText("开始模拟") || a.replay.cfg.APIKey != "" {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("低"); err != nil {
		t.Fatal(err)
	}
	if a.config.EnableThinking || !a.replay.cfg.EnableThinking {
		t.Fatal("replay changed saved thinking settings")
	}
	s, err := a.sample()
	if err != nil || s.Total != 10 || s.Unscored != 1 {
		t.Fatal("default replay range")
	}
	r := &a.replay
	for i, name := range []string{"demo/example-12b", a.config.Model} {
		var stats core.ReplayStats
		for j := range 10 {
			ok := j < []int{4, 6}[i]
			item := core.ReplayItem{Correct: &ok, Mode: "free", ElapsedMS: []int64{2189, 3456}[i]}
			if j == 8 {
				item.Correct = nil
			}
			stats.Add(item)
		}
		r.reports = append(r.reports, core.ReplayReport{Model: name, Thinking: "low", Stats: stats, At: time.Date(2026, 12, 27, 19, 10-i*3, 0, 0, time.Local)})
	}
	tt.Frame()
	snap(t, tt, "replay")
	compact := ui.NewTester(a.view, 900, 640)
	snap(t, compact, "replaySmall")
	r.current = a.history[2]
	r.runModel = r.cfg.Model
	r.running = true
	a.busy = "模拟答题  3 / 10"
	a.preview = "模型服务返回的预览会在这一行滚动更新。"
	a.modelStarted = time.Now().Add(-1700 * time.Millisecond)
	yes := true
	for i := range 2 {
		item := core.ReplayItem{Num: i + 1, Question: "《过秦论》的作者贾谊在文帝时期就任什么官职？", Answer: "博士", Reference: "博士", Correct: &yes, Mode: "free", ElapsedMS: 2100}
		r.items = append(r.items, item)
		r.stats.Add(item)
	}
	tt.Frame()
	if !tt.HasText(a.preview) || !tt.HasText("停止") {
		t.Fatal(tt.Texts())
	}
	snap(t, tt, "replayLive")
	r.running = false
	a.busy = ""
	r.reports = nil
	r.lastLine = a.preview
	tt.Frame()
	snap(t, tt, "replayDone")
	r.start = "101"
	if _, err := a.sample(); err == nil {
		t.Fatal("out of bounds")
	}
}

func TestReplayEmpty(t *testing.T) {
	a := fixture()
	a.openReplay()
	tt := ui.NewTester(a.view, 900, 640)
	if tt.HasText("开始模拟") || !tt.HasText("暂无可回放的记录") {
		t.Fatal(tt.Texts())
	}
}
