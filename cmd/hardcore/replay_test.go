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
	r.current = a.history[2]
	r.runModel = r.cfg.Model
	r.running = true
	a.busy = "模拟答题  3 / 10"
	a.preview = "模型服务返回的预览会在这一行滚动更新。"
	a.modelStarted = time.Now().Add(-1700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(a.preview) || !tt.HasText("停止") {
		t.Fatal(tt.Texts())
	}
	r.start = "101"
	if _, err := a.sample(); err == nil {
		t.Fatal("out of bounds")
	}
}
