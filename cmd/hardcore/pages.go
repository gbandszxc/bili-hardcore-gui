package main

import (
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"time"
)

func (a *desktop) settingsView(c *ui.Context) {
	busy := a.busy != ""
	label(c, "模型设置", 26, ink).Bold()
	ui.Row(c).Gap(20).AlignItems(ui.Start).Children(func() {
		card(c).Grow(1).Basis(0).Gap(10).Children(func() {
			a.providers(c, busy)
			label(c, "Chat Completions 接口地址", 14, muted)
			urlField := ui.TextInput(c.Key("address"), &a.draft.BaseURL).Label("接口地址").Height(42).Radius(10).FontSize(15).Placeholder("https://example.com/v1 或本机网关地址").Disabled(busy)
			if urlField.Changed() {
				a.resetCatalog()
				a.provider = providerName(a.draft.BaseURL)
				a.draft.ExtraJSON = ""
			}
			hint := "本机免密服务可留空"
			same := a.config.APIKey != "" && a.draft.BaseURL == a.config.BaseURL
			ui.Row(c).Children(func() {
				label(c, "API Key", 14, muted)
				ui.Spacer(c)
				if same {
					ui.Checkbox(c.Key("clearKey"), &a.clearKey, "不使用已存密钥").Disabled(busy)
					if !a.clearKey {
						hint = "已配置，留空继续使用"
					}
				}
			})
			keyField := ui.TextInput(c.Key("api-key"), &a.key).Label("API Key").Height(42).Radius(10).FontSize(15).Placeholder(hint).Disabled(busy).Password()
			if keyField.Changed() {
				a.models = nil
				a.customModel = false
			}
			ui.Row(c).Gap(10).Children(func() {
				label(c, "模型名称", 14, muted)
				if len(a.models) > 0 {
					label(c, fmt.Sprintf("%d 个可用", len(a.models)), 13, green)
					ui.Spacer(c)
					ui.Checkbox(c.Key("writeModel"), &a.customModel, "手动输入").Disabled(busy)
				}
			})
			ui.Row(c).Gap(10).Children(func() {
				if len(a.models) > 0 && !a.customModel {
					a.picker(c, busy)
				} else {
					ui.TextInput(c.Key("typedModel"), &a.draft.Model).Label("模型名称").Placeholder("可直接填写模型 ID").Grow(1).Basis(0).Height(42).Radius(10).FontSize(15).Disabled(busy)
				}
				small(c, "获取模型", busy || a.draft.BaseURL == "", a.fetchModels)
			})

			a.depth(c, busy)
			a.advancedSettings(c, busy)
		})
		card(c).Width(260).Gap(16).Children(func() {
			label(c, "账号与数据", 18, ink).Bold()
			if a.localOnly {
				label(c, "本地回放，账号未同步", 14, muted)
			} else if a.logged {
				label(c, fmt.Sprintf("已登录  ·  Lv.%d", a.account.Level), 15, green)
			} else {
				label(c, "未登录", 14, muted)
			}
			if a.localOnly {
				small(c, "同步账号", busy, a.reload)
			} else {
				small(c, "切换扫码账号", busy, func() { a.page = 0; a.login() })
			}
			if a.logged {
				small(c, "退出登录", busy, func() { a.askLogout = true })
			}
			ui.Divider(c)
			label(c, "保存的密钥与登录信息使用 Windows 当前用户加密。旧版配置只读保留。", 14, muted).LineHeight(1.5)
			label(c, "自动答题会将题目和选项发送给模型服务商，可能产生费用。", 14, muted).LineHeight(1.5)
		})
	})
}

func (a *desktop) records(c *ui.Context) {
	n := len(a.history)
	ui.Row(c).Children(func() {
		label(c, "答题记录", 26, ink).Bold()
		ui.Spacer(c)
		label(c, fmt.Sprintf("本轮已记录  %d  题", n), 14, muted)
	})
	if n == 0 {
		card(c).Center().Padding(40).Children(func() {
			ui.Image(c, a.banner).Size(236, 126)
			label(c, "还没有答题记录", 19, ink).Bold()
			label(c, "答题后可在这里查看本轮的选择和得分", 14, muted)
			small(c, "返回试炼", false, func() { a.page = 0 })
		})
	}
	for i := n - 1; i >= 0; i-- {
		item := a.history[i]
		card(c).Padding(18, 22).Gap(9).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				label(c, fmt.Sprintf("%02d", item.Num), 15, muted).Bold()
				label(c, item.Question, 16, ink).Grow(1).Bold()
				result, col := "未得分", red
				if item.Correct {
					result, col = "答对", green
				}
				label(c, result, 14, col).Bold()
			})
			label(c, fmt.Sprintf("选择  %s     ·     累计 %d 分", item.Answer, item.Score), 14, muted)
		})
	}
}

func (a *desktop) play(c *ui.Context) {
	q := a.question
	busy := a.busy != ""
	ui.Row(c).Children(func() {
		label(c, fmt.Sprintf("第 %d 题   /   100", q.Num), 22, ink).Bold()
		ui.Spacer(c)
		label(c, fmt.Sprintf("当前得分   %d", a.result.Score), 16, green).Bold()
	})
	ui.Box(c).Height(7).Radius(4).Background(line).Children(func() { ui.Box(c).FillHeight().WidthPercent(float32(q.Num)).Radius(4).Background(coral) })
	card(c).Gap(14).Children(func() {
		label(c, q.Text, 21, ink).Bold().LineHeight(1.5).MarginBottom(10)
		for i, ans := range q.Answers {
			row := ui.Row(c.Key(i)).Label(ans.Text).Role(ui.RoleButton).Focusable().MinHeight(54).Padding(12, 18).Radius(12).Gap(16)
			col := line
			if !busy {
				row.Cursor(ui.CursorPointer).OnClick(func() { a.resume(true, i) })
				if row.Hovered() {
					row.Background(tint)
					col = coral
				}
			}
			row.Border(1, col).Children(func() {
				label(c, string(rune('A'+i)), 16, red).Bold()
				label(c, ans.Text, 16, ink).Grow(1)
			})
		}
	})
	ui.Row(c).Gap(16).Children(func() {
		if busy {
			if a.progress != "" {
				a.modelActivity(c, a.config.Model)
			} else {
				label(c, a.busy+"…", 14, muted)
			}
		} else {
			small(c, "返回首页", false, func() { a.question = bili.Question{} })
			label(c, "点击选项直接提交本题", 14, muted)
			ui.Spacer(c)
			action(c, "交给 AI 继续", false, func() { a.resume(false, -1) })
		}
	})
}

func (a *desktop) finished(c *ui.Context) {
	a.bannerView(c, "本轮试炼已结束", "成绩来自哔哩哔哩答题结果")
	card(c).Center().Padding(42).Children(func() {
		label(c, fmt.Sprintf("%d 分", a.result.Score), 48, coral).Bold()
		if a.result.Pass {
			label(c, "恭喜，已通过试炼！", 22, green).Bold()
		} else {
			label(c, "本轮未通过", 20, muted)
		}
		ui.Row(c).Gap(14).Children(func() {
			a.resultButtons(c, "返回首页", func() { a.done = false; a.reload() })
		})
	})
}

func (a *desktop) resultButtons(c *ui.Context, primary string, fn func()) {
	busy := a.busy != ""
	ui.Button(c.Key("records"), "查看记录").Size(132, 44).Radius(12).FontSize(15).FontWeight(600).Disabled(busy).OnClick(func() { a.page = 1 })
	ui.PrimaryButton(c.Key("next"), primary).Size(132, 44).Radius(12).FontSize(15).FontWeight(600).Disabled(busy).OnClick(fn)
}

func (a *desktop) membership(c *ui.Context) {
	title, desc := "试炼暂不可用", "当前无法开启新一轮试炼，请稍后同步状态。"
	if a.senior {
		title = "你已是硬核会员"
		desc = "身份已由哔哩哔哩确认，当前无需再次答题。"
	} else if a.hasResult && a.result.Chance == 0 {
		desc = "本轮答题机会已用完，开放时间请以哔哩哔哩客户端为准。"
	}
	a.bannerView(c, title, desc)
	card(c).Center().Padding(36).Gap(18).Children(func() {
		if a.hasResult {
			col := muted
			state := "最近一次试炼"
			if a.result.Pass {
				col = green
				state = "已通过试炼"
			}
			label(c, state, 16, col).Bold().Padding(6, 18).Background(paper).Radius(16)
			ui.Row(c).Gap(8).Children(func() {
				label(c, fmt.Sprint(a.result.Score), 62, coral).Bold()
				label(c, "分", 23, ink).Bold().MarginTop(24)
			})
			if len(a.history) > 0 {
				label(c, fmt.Sprintf("本轮记录  %d  题", len(a.history)), 14, muted)
			}
		} else {
			label(c, "暂时无法获取试炼成绩", 16, muted)
		}
		ui.Row(c).Gap(14).MarginTop(6).Children(func() {
			if len(a.history) > 0 && len(a.verifyIDs) == 0 {
				ui.Button(c.Key("refresh"), "刷新状态").Size(132, 44).Radius(12).FontSize(15).FontWeight(600).Disabled(a.busy != "").OnClick(a.reload)
				a.resultButtons(c, "模拟答题", a.openReplay)
			} else {
				a.resultButtons(c, "刷新状态", a.reload)
			}
		})
	})
}

func (a *desktop) modelActivity(c *ui.Context, model string) {
	c.After(60 * time.Millisecond)
	elapsed := time.Since(a.modelStarted).Seconds()
	ui.Row(c).FillWidth().Height(44).Radius(12).Padding(0, 16).Gap(12).Background(tint).Children(func() {
		ui.Row(c).Gap(3).Children(func() {
			for i := range 5 {
				height := float32(5 + 11*(1+math.Sin(elapsed*6-float64(i)*1.2))/2)
				ui.Box(c).Size(3, height).Radius(2).Background(coral)
			}
		})
		label(c, model, 14, red).MaxWidthPercent(40).Bold().SingleLine().TruncateStart().Tooltip(model)
		ui.Box(c).Grow(1).Basis(0).Height(26).Clip().Justify(ui.Center).Children(func() {
			if a.preview != "" {
				label(c, a.preview, 14, ink).SingleLine().TruncateStart()
			} else {
				label(c, a.progress, 14, ink).SingleLine().Translate(0, float32(18*math.Max(0, 1-time.Since(a.stageStarted).Seconds()*5)))
			}
		})
		label(c, fmt.Sprintf("%.1f 秒", elapsed), 13, muted)
	})
}

func (a *desktop) logout() {
	e, err := core.Open()
	if err != nil {
		a.fail(err.Error())
		return
	}
	release, err := core.Lock(e.Dir)
	if err != nil {
		a.fail(err.Error())
		return
	}
	defer release()
	if err = e.SaveAuth(bili.Auth{}); err != nil {
		a.fail(err.Error())
		return
	}
	a.question = bili.Question{}
	a.mid = ""
	a.logged = false
	a.senior = false
	a.unavailable = false
	a.history = nil
	a.replay = replayState{}
	a.page = 0
	a.done = false
	a.clearCaptcha()
	a.notice = "已退出当前应用"

}
