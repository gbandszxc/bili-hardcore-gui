package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"bili-hardcore-gui/internal/core"
	"bili-hardcore-gui/internal/llm"
)

const replayPage = 3

type replayState struct {
	start, limit       string
	cfg                llm.Config
	models             []string
	search             string
	manual             bool
	running            bool
	current            core.Entry
	stats              core.ReplayStats
	items              []core.ReplayItem
	reports            []core.ReplayReport
	runModel, lastLine string
}

func (a *desktop) openReplay() {
	a.page = replayPage
	if a.replay.start == "" && a.replay.limit == "" {
		a.initReplay()
	}
	a.refreshReports()
}

func (a *desktop) initReplay() {
	cfg := a.config
	cfg.APIKey = ""
	a.replay = replayState{start: "1", limit: "10", cfg: cfg}
}

func (a *desktop) sample() (core.ReplaySet, error) {
	start, e1 := strconv.Atoi(strings.TrimSpace(a.replay.start))
	n, e2 := strconv.Atoi(strings.TrimSpace(a.replay.limit))
	if e1 != nil || e2 != nil || start < 1 {
		return core.ReplaySet{}, errors.New("起始位置和题数请填正整数")
	}
	return core.NewReplay(a.history, start-1, n)
}

func (a *desktop) refreshReports() {
	a.replay.reports = nil
	s, err := a.sample()
	if err != nil || a.mid == "" {
		return
	}
	e, err := core.Open()
	if err != nil || e.Auth.MID != a.mid {
		a.fail("账号已变更或无法读取，请同步状态")
		return
	}
	a.replay.reports, err = e.ReplayReports(s)
	if err != nil {
		a.fail("无法读取模拟对比记录")
	}
}

func (a *desktop) fetchReplayModels() {
	cfg := a.config
	a.start("读取可用模型", false, func(ctx context.Context, e *core.Engine) (change, error) {
		ids, err := llm.ListModels(ctx, cfg)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, errors.New("模型列表为空，可手动填写模型名称")
		}
		return func() {
			a.replay.models = ids
			a.replay.manual = false
			a.replay.search = ""
		}, nil
	})
}

func (a *desktop) runReplay() {
	if a.busy != "" {
		return
	}
	s, err := a.sample()
	if err != nil {
		a.fail(err.Error())
		return
	}
	r := &a.replay
	cfg := r.cfg
	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.BaseURL != a.config.BaseURL {
		a.fail("模型服务已变更，请重新进入模拟答题")
		return
	}
	cfg.APIKey = a.config.APIKey
	if cfg.EnableThinking != a.config.EnableThinking || cfg.ReasoningEffort != a.config.ReasoningEffort {
		effort := "off"
		if cfg.EnableThinking {
			effort = cfg.ReasoningEffort
		}
		cfg = cfg.WithThinking(effort)
	}
	if err := llm.Validate(cfg); err != nil {
		a.fail(err.Error())
		return
	}
	r.running = true
	r.runModel = cfg.Model
	r.items = nil
	r.stats = core.ReplayStats{}
	r.lastLine = ""
	history, mid := a.history, a.mid
	a.start("正在模拟", false, func(ctx context.Context, e *core.Engine) (change, error) {
		finish := func() {
			r.running = false
			r.current = core.Entry{}
			a.refreshReports()
		}
		if e.Auth.MID != mid || !reflect.DeepEqual(history, e.History) {
			return finish, errors.New("答题记录已更新，请先同步状态")
		}
		events := core.ReplayEvents{
			Begin: func(q core.Entry) {
				a.win.Update(func() {
					r.current = q
					a.busy = fmt.Sprintf("模拟答题  %d / %d", r.stats.Completed+1, s.Total)
					a.modelStarted = time.Now()
					a.stageStarted = a.modelStarted
					a.progress = "正在连接模型服务"
					a.preview = ""
				})
			},
			Progress: func(stage string) {
				a.win.Update(func() { a.stageStarted = time.Now(); a.progress = stage })
			},
			Preview: func(line string) {
				a.win.Update(func() { a.preview = line })
			},
			Answer: func(item core.ReplayItem) error {
				a.win.Update(func() {
					r.stats.Add(item)
					r.items = append(r.items, item)
					r.lastLine = a.preview
				})
				return nil
			},
		}
		stats, runErr := s.Run(ctx, cfg, e.Categories, events)
		if stats.Completed > 0 {
			if saveErr := e.SaveReplay(s, cfg, stats); saveErr != nil && runErr == nil {
				runErr = errors.New("模拟已完成，但对比记录保存失败")
			}
		}
		return finish, runErr
	})
}

// --replay loads local data even if the Bilibili service is unavailable.
func (a *desktop) loadLocalReplay() {
	a.localOnly = true
	e, err := core.Open()
	if err != nil {
		a.fail(err.Error())
		return
	}
	a.config = e.Config
	a.selectEndpoint(e.Config.BaseURL, true)
	a.history = e.History
	a.mid = e.Auth.MID
	a.openReplay()
}
