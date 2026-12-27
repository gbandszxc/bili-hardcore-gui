package main

import (
	"bili-hardcore-gui/internal/core"
	"fmt"
	"github.com/egoist/mygo/ui"
)

func (a *desktop) replayView(c *ui.Context) {
	r := &a.replay
	busy := a.busy != ""
	ui.Row(c).Gap(14).Children(func() {
		label(c, "模拟答题", 26, ink).Bold()
		label(c, "不提交到 B 站", 13, green).Bold().Padding(5, 10).Background(ui.Hex("#E6F7F1")).Radius(8)
		ui.Spacer(c)
		label(c, fmt.Sprintf("本地记录   %d  题", len(a.history)), 14, muted)
	})
	if len(a.history) == 0 {
		card(c).Center().Padding(40).Children(func() {
			ui.Image(c, a.banner).Size(236, 126)
			label(c, "当前账号在本机暂无试炼记录", 19, ink).Bold()
			label(c, "回放需要至少一条真实试炼记录。已是硬核会员但本机没有记录时也无法回放。", 14, muted)
			small(c, "同步状态", busy, a.reload)
		})
		return
	}
	s, err := a.sample()
	card(c).Gap(13).Padding(18, 22).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			label(c, "测试模型", 14, muted)
			if len(r.models) > 0 && !r.manual {
				modelPicker(c, busy, r.models, &r.search, &r.cfg.Model)
			} else {
				ui.TextInput(c.Key("simModel"), &r.cfg.Model).Label("测试模型").Placeholder("输入模型 ID").FontSize(15).Grow(1).Basis(0).Height(42).Radius(10).Disabled(busy)
			}
			if len(r.models) > 0 {
				ui.Checkbox(c.Key("simManual"), &r.manual, "手动输入").Disabled(busy)
			}
			small(c, "获取模型", busy, a.fetchReplayModels)
			small(c, "更换服务商", busy, func() { a.page = 2 })
		})
		ui.Row(c).Gap(10).Children(func() {
			depthPicker(c, busy, providerName(r.cfg.BaseURL), &r.cfg, false)
			ui.Spacer(c)
			label(c, "从第", 14, muted)
			from := ui.TextInput(c.Key("from"), &r.start).Label("起始位置").Size(58, 36).Radius(9).FontSize(15).Disabled(busy)
			label(c, "题起，测", 14, muted)
			count := ui.TextInput(c.Key("count"), &r.limit).Label("模拟题数").Size(58, 36).Radius(9).FontSize(15).Disabled(busy)
			label(c, "题", 14, muted)
			if from.Changed() || count.Changed() {
				r.stats = core.ReplayStats{}
				r.items = nil
				r.lastLine = ""
				r.runModel = ""
				s, err = a.sample()
				a.refreshReports()
			}
			action(c, "开始模拟", busy || err != nil, a.runReplay)
		})
		if err != nil {
			label(c, err.Error(), 14, red)
			return
		}
		hint := fmt.Sprintf("原题单选 %d 题，按原选项判分。", s.Choice)
		if s.Free > 0 {
			hint = fmt.Sprintf("旧记录缺少选项，%d 题按简答文字比对，同义表达可能不匹配。", s.Free)
		}
		label(c, fmt.Sprintf("%s本组 %d 题可评分，%d 题只计时。", hint, s.Total-s.Unscored, s.Unscored), 13, muted)
	})
	if err != nil {
		return
	}
	if r.running && r.current.Question != "" {
		card(c).Gap(12).Padding(18, 22).Children(func() {
			label(c, fmt.Sprintf("%02d    %s", r.current.Num, r.current.Question), 18, ink).Bold().LineHeight(1.4)
			for i, v := range r.current.Options {
				label(c, fmt.Sprintf("%c    %s", 'A'+i, v), 14, muted)
			}
			a.modelActivity(c, r.runModel)
		})
	}
	if r.running || r.stats.Completed > 0 {
		a.replaySummary(c, s)
	}
	if !r.running {
		a.compareView(c, s)
	}
	if len(r.items) > 0 {
		label(c, "本次明细", 18, ink).Bold()
		for i := len(r.items) - 1; i >= 0; i-- {
			replayDetail(c, r.items[i])
		}
	}
}

func seconds(ms int64) string {
	return fmt.Sprintf("%.2f 秒", float64(ms)/1000)
}

func percent(stats core.ReplayStats) string {
	if stats.Accuracy == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *stats.Accuracy)
}

func metricName(s core.ReplaySet) string {
	if s.Free == 0 {
		return "单选正确率"
	}
	if s.Choice == 0 {
		return "简答匹配率"
	}
	return "综合匹配率"
}

func (a *desktop) replaySummary(c *ui.Context, s core.ReplaySet) {
	r := &a.replay
	stats := r.stats
	card(c).Gap(12).Padding(18, 22).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			for i, v := range [][2]string{
				{metricName(s), percent(stats)},
				{"命中 / 可评分", fmt.Sprintf("%d / %d", stats.Correct, stats.Scored)},
				{"平均每题", seconds(stats.AverageMS)},
				{"累计耗时", seconds(stats.TotalMS)},
			} {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					col := ink
					if i == 0 {
						col = coral
					}
					label(c, v[0], 13, muted)
					label(c, v[1], 22, col).Bold()
				})
			}
		})
		ui.Box(c).Height(6).Background(line).Radius(3).Children(func() {
			ui.Box(c).FillHeight().WidthPercent(float32(stats.Completed) * 100 / float32(s.Total)).Radius(3).Background(coral)
		})
		ui.Row(c).Gap(12).Children(func() {
			label(c, r.runModel, 14, ink).Bold().SingleLine().TruncateStart().Grow(1).Basis(0).Tooltip(r.runModel)
			label(c, fmt.Sprintf("已完成  %d / %d", stats.Completed, s.Total), 14, green)
		})
		if !r.running && r.lastLine != "" {
			ui.Row(c).Gap(12).Background(tint).Padding(10, 14).Radius(10).Children(func() {
				label(c, "末题预览", 13, red).Bold()
				label(c, r.lastLine, 14, ink).SingleLine().TruncateStart().Grow(1).Basis(0)
			})
		}
	})
}

func (a *desktop) compareView(c *ui.Context, s core.ReplaySet) {
	card(c).Padding(18, 22).Gap(12).Children(func() {
		ui.Row(c).Children(func() {
			label(c, "同组对比", 18, ink).Bold()
			ui.Spacer(c)
			label(c, "仅对比题目、顺序和分区一致的记录", 13, muted)
		})
		if len(a.replay.reports) == 0 {
			label(c, "在上方选择模型开始模拟。换个模型再跑一遍，就能比较结果。", 14, muted)
			return
		}
		row := func(name, effort, score, avg, total, at string, header bool) {
			col := ink
			if header {
				col = muted
			}
			ui.Row(c).Gap(10).Children(func() {
				model := label(c, name, 14, col).SingleLine().TruncateStart().Grow(1).Basis(0)
				if !header {
					model.Tooltip(name)
				}
				for i, text := range []string{effort, score, avg, total, at} {
					color := col
					if !header && i == 1 {
						color = green
					}
					label(c, text, 14, color).Width([]float32{62, 106, 96, 96, 106}[i]).SingleLine()
				}
			})
		}
		row("模型", "思考", metricName(s), "平均每题", "累计耗时", "运行时间", true)
		for _, run := range a.replay.reports {
			ui.Divider(c)
			effort := map[string]string{"off": "关闭", "low": "低", "medium": "中", "high": "高", "max": "最高", "xhigh": "最高"}[run.Thinking]
			row(run.Model, effort, percent(run.Stats), seconds(run.Stats.AverageMS), seconds(run.Stats.TotalMS), run.At.Local().Format("01-02 15:04"), false)
		}
	})
}

func replayDetail(c *ui.Context, item core.ReplayItem) {
	card(c).Padding(16, 22).Gap(10).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			label(c, fmt.Sprintf("%02d", item.Num), 14, muted).Bold()
			label(c, item.Question, 15, ink).Bold().Grow(1).Basis(0)
			label(c, seconds(item.ElapsedMS), 13, muted)
			status, col := "仅计时", muted
			if item.Correct != nil {
				status, col = "未匹配", red
				if *item.Correct {
					status, col = "匹配", green
				}
				if item.Mode == "choice" {
					status = "答错"
					if *item.Correct {
						status = "答对"
					}
				}
			}
			label(c, status, 14, col).Bold()
		})
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			label(c, "模型答案    "+item.Answer, 14, ink).Grow(1).Basis(0)
			ref := item.Reference
			if item.Correct == nil {
				ref = "原题未得分，暂无参考"
			}
			label(c, "参考答案    "+ref, 14, muted).Grow(1).Basis(0)
		})
	})
}
