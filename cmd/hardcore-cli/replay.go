package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/url"
	"strings"

	"bili-hardcore-gui/internal/core"
	"bili-hardcore-gui/internal/llm"
)

func validateReplay(o options, fs *flag.FlagSet) error {
	if o.compare && (o.dryRun || o.preview || o.model != "" || o.modelURL != "" || o.thinking != "") {
		return errors.New("--compare 只支持 --offset 和 --limit")
	}
	if o.offset < 0 {
		return errors.New("--offset 不能小于 0")
	}
	var empty bool
	fs.Visit(func(f *flag.Flag) {
		if strings.TrimSpace(f.Value.String()) == "" {
			empty = true
		}
	})
	if empty {
		return errors.New("回放参数不可留空")
	}
	switch o.thinking {
	case "", "off", "low", "medium", "high", "max":
	default:
		return errors.New("--thinking 支持 off、low、medium、high 或 max")
	}
	if o.modelURL != "" {
		address := strings.TrimSpace(o.modelURL)
		if !strings.Contains(address, "://") {
			address = "http://" + address
		}
		u, err := url.Parse(address)
		if err != nil || !(strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()) || llm.Validate(llm.Config{BaseURL: address, Model: "local"}) != nil {
			return errors.New("--url 仅允许免密的本地模型网关")
		}
	}
	return nil
}

func replayConfig(saved llm.Config, o options) llm.Config {
	return runConfig(saved, o).WithThinking(o.thinking)
}

func (c *cli) replay(ctx context.Context, o options) error {
	set, err := core.NewReplay(c.History, o.offset, o.limit)
	if err != nil {
		return err
	}
	if o.compare {
		reports, err := c.ReplayReports(set)
		if err != nil {
			return errors.New("无法读取本地模拟统计")
		}
		rows := make([]map[string]any, 0, len(reports))
		for _, r := range reports {
			rows = append(rows, map[string]any{"model": r.Model, "thinking": r.Thinking, "at": r.At, "stats": r.Stats})
		}
		return c.emit("replay_comparison", "同组模拟结果，按时间倒序排列", map[string]any{"samples": set, "runs": rows})
	}
	cfg := replayConfig(c.Config, o)
	thinking := "off"
	if cfg.EnableThinking {
		thinking = strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort))
		switch thinking {
		case "low", "medium", "high", "max":
		case "xhigh":
			thinking = "max"
		default:
			thinking = "high"
		}
	}
	data := map[string]any{
		"model": cfg.Model, "offset": o.offset, "limit": o.limit, "samples": set,
		"thinking": thinking, "enable_thinking": cfg.EnableThinking, "reasoning_effort": thinking,
		"preview": o.preview && cfg.EnableThinking,
	}
	if o.dryRun {
		return c.emit("replay_plan", "仅统计历史样本，未调用模型。无选项记录用简答严格匹配，原错题不计分。", data)
	}
	if llm.Validate(cfg) != nil {
		return errModel
	}
	if err = c.emit("replay_started", "正在回放历史样本，无选项记录用简答严格匹配，原错题不计分。", data); err != nil {
		return err
	}
	events := core.ReplayEvents{
		Answer: func(item core.ReplayItem) error { return c.emit("replay_answer", "回放结果", item) },
	}
	if o.preview && cfg.EnableThinking {
		var num int
		events.Begin = func(entry core.Entry) { num = entry.Num }
		events.Preview = func(line string) {
			if key := strings.TrimSpace(cfg.APIKey); key != "" {
				line = strings.ReplaceAll(line, key, "***")
			}
			c.emit("replay_preview", "模型预览", map[string]any{"num": num, "text": line})
		}
	}
	stats, runErr := set.Run(ctx, cfg, c.Categories, events)
	if stats.Completed > 0 && c.Dir != "" {
		if err := c.SaveReplay(set, cfg, stats); err != nil {
			c.emit("warning", "未能在本机保存回放统计", nil)
		}
	}
	msg := "回放完成"
	if runErr != nil {
		msg = "回放中断，以下为已完成题目的统计"
	}
	if err = c.emit("replay_finished", msg, stats); err != nil {
		return err
	}
	return runErr
}
