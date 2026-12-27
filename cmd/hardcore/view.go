package main

import (
	"bili-hardcore-gui/internal/art"
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

var (
	coral = ui.Hex("#EF5549")
	red   = ui.Hex("#C23530")
	ink   = ui.Hex("#24283D")
	muted = ui.Hex("#666D80")
	line  = ui.Hex("#E6E5E5")
	white = ui.Hex("#FFFFFF")
	paper = ui.Hex("#F8F8FA")
	tint  = ui.Hex("#FFF0EB")
	green = ui.Hex("#147760")
)

func label(c *ui.Context, s string, size float32, col ui.Color) ui.Element {
	return ui.Text(c, s).FontSize(size).TextColor(col)
}

func card(c *ui.Context) ui.Element {
	return ui.Column(c).Background(white).Border(1, line).Radius(20).Padding(24).Gap(16)
}

func action(c *ui.Context, name string, disabled bool, fn func()) {
	ui.PrimaryButton(c.Key(name), name).Height(38).Radius(10).FontSize(14).FontWeight(600).Disabled(disabled).OnClick(fn)
}

func small(c *ui.Context, name string, disabled bool, fn func()) {
	ui.Button(c.Key(name), name).Padding(6, 10).Height(38).Radius(10).FontSize(14).Disabled(disabled).OnClick(fn)
}

func (a *desktop) icon(name string) *ui.Bitmap {
	if a.icons[name] == nil {
		a.icons[name] = ui.NewBitmap(art.Icon(name))
	}
	return a.icons[name]
}

func (a *desktop) view(c *ui.Context) {
	c.SetTheme(a.theme)
	busy := a.busy != ""
	ui.Column(c).Fill().Background(paper).Children(func() {
		ui.Row(c).Height(72).Padding(0, 26).Gap(9).Background(white).BorderWidth(0, 0, 1, 0).BorderColor(line).Children(func() {
			ui.Image(c, a.icon("logo")).Size(38, 38)
			label(c, "硬核试炼", 21, ink).Bold().MarginRight(10)
			for _, i := range []int{0, 1, replayPage, 2} {
				name := []string{"开始试炼", "答题记录", "模型设置", "模拟答题"}[i]
				if i == replayPage && len(a.verifyIDs) > 0 {
					continue
				}
				col, bg := muted, white
				if i == a.page {
					col, bg = red, tint
				}
				item := ui.Row(c.Key(name)).Label(name).Role(ui.RoleButton).Focusable().Center().Size(94, 37).Radius(11).Cursor(ui.CursorPointer)
				disabled := busy && !(a.answering && (i == 0 || i == 1))
				item.Disabled(disabled)
				if !disabled && item.Hovered() && i != a.page {
					bg = paper
				}
				item.Background(bg).OnClick(func() {
					if !disabled {
						a.notice = ""
						a.failed = false
						if i == replayPage {
							a.openReplay()
						} else {
							a.page = i
							if i == 0 && a.localOnly {
								a.reload()
							}
						}
					}
				}).Children(func() { label(c, name, 15, col).FontWeight(600) })
			}
			ui.Spacer(c)
			if a.localOnly {
				label(c, "本地回放", 14, muted)
			} else if a.logged {
				if a.senior {
					label(c, "硬核会员", 13, ui.Hex("#825017")).Bold().Padding(5, 10).Background(ui.Hex("#FFEBC4")).Radius(8)
				} else {
					ui.Box(c).Size(8, 8).Radius(4).Background(green)
				}
				label(c, a.account.Name, 14, ink).MaxWidth(138).NoWrap()
				label(c, fmt.Sprintf("Lv.%d", a.account.Level), 12, red).Bold().Padding(4, 8).Background(tint).Radius(6)
			} else {
				label(c, "未登录", 14, muted)
			}
		})
		var position *ui.ScrollState
		if a.page == 1 {
			a.recordHeader(c)
			position = &a.recordScroll
		}
		ui.Scroll(c.Key(a.page)).TrackScroll(position).Grow(1).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1210).AlignSelf(ui.Center).Padding(28, 38, 10, 38).Gap(20).Children(func() {
				switch a.page {
				case 1:
					a.records(c)
				case 2:
					a.settingsView(c)
				case replayPage:
					a.replayView(c)
				default:
					switch {
					case a.qr != nil:
						a.loginView(c)
					case !a.logged:
						a.welcome(c)
					case a.senior || a.unavailable:
						a.membership(c)
					case a.done:
						a.finished(c)
					case a.question.ID > 0:
						a.play(c)
					default:
						a.home(c)
					}
				}
			})
		})
		ui.Row(c).Height(58).Padding(0, 38).Gap(12).Children(func() {
			if busy {
				label(c, a.busy+"…", 14, muted)
				ui.Spacer(c)
				small(c, "停止", false, func() {
					if a.cancel != nil {
						a.cancel()
					}
				})
			} else if a.notice != "" {
				col := green
				if a.failed {
					col = red
				}
				label(c, a.notice, 14, col).Grow(1).MaxLines(2)
				small(c, "关闭提示", false, func() { a.notice = ""; a.failed = false })
			} else {
				model := a.config.Model
				if model == "" {
					model = "尚未配置"
				}
				if a.page == replayPage {
					label(c, "模拟仅调用模型服务，可能产生费用。正式成绩和模型设置保持不变。", 13, muted).Grow(1).Basis(0).MaxLines(2)
				} else {
					label(c, "当前模型   "+model, 13, muted).Grow(1).Basis(0).SingleLine()
				}
				if a.page == replayPage {
					small(c, "刷新对比", false, a.refreshReports)
				} else if !(a.page == 0 && (a.senior || a.unavailable)) {
					small(c, "同步状态", false, a.reload)
				}
			}
			if len(a.verifyIDs) == 0 {
				a.updateControls(c)
			}
		})
	})
	a.confirmations(c)
}

func (a *desktop) bannerView(c *ui.Context, title, subtitle string) {
	ui.Row(c).Height(168).Gradient(ui.Hex("#FFE9DE"), ui.Hex("#FFF3DF"), 15).Radius(22).Padding(0, 36).Children(func() {
		ui.Column(c).Grow(1).Gap(12).Children(func() {
			label(c, title, 31, ink).Bold()
			label(c, subtitle, 15, ui.Hex("#694F4B"))
		})
		ui.Image(c, a.banner).Size(298, 162).Fit(ui.Contain)
	})
}

func (a *desktop) home(c *ui.Context) {
	desc := "每轮 100 题，选择你擅长的分类开始试炼。"
	if a.hasResult {
		desc = fmt.Sprintf("剩余机会  %d 次      /      最近得分  %d 分      /      每轮  100 题", a.result.Chance, a.result.Score)
	}
	handoff := len(a.verifyIDs) > 0
	if handoff {
		a.bannerView(c, "完成验证后交给 CLI", "请确认分类并亲自输入验证码。成功后窗口将自动关闭。")
	} else {
		a.bannerView(c, "今天，挑战硬核会员", desc)
	}
	busy := a.busy != ""
	ui.Row(c).Gap(20).AlignItems(ui.Stretch).Children(func() {
		card(c).Grow(1).Basis(0).Children(func() {
			ui.Row(c).Children(func() {
				label(c, "选择答题分类", 19, ink).Bold()
				ui.Spacer(c)
				label(c, fmt.Sprintf("已选 %d / 3", len(a.selected)), 13, red).Bold().Padding(5, 10).Radius(8).Background(tint)
			})
			for start := 0; start < len(a.categories); start += 4 {
				ui.Row(c).Gap(12).Children(func() {
					for i := start; i < start+4; i++ {
						if i < len(a.categories) {
							a.tile(c, a.categories[i])
						} else {
							ui.Box(c).Grow(1).Basis(0)
						}
					}
				})
			}
			if len(a.categories) == 0 {
				label(c, "暂无分类，请同步状态", 14, muted)
			}
			ui.Spacer(c)
			ui.Row(c).Gap(8).Children(func() {
				picked := strings.Join(a.selected, "、")
				if picked == "" {
					picked = "点击卡片选择 1 至 3 项"
				}
				label(c, picked, 14, muted).Grow(1)
				if !handoff {
					small(c, "继续上次答题", busy, func() { a.resume(a.manual, -1) })
				}
			})
		})
		card(c).Width(320).Gap(13).Children(func() {
			ui.Row(c).Children(func() {
				label(c, "图形验证", 19, ink).Bold()
				ui.Spacer(c)
				small(c, "换一张", busy || a.verification == nil, a.captcha)
			})
			box := ui.Box(c.Key("image")).Height(92).Background(paper).Radius(12).Center()
			if a.verification == nil {
				box.Children(func() { small(c, "获取验证码", busy, a.captcha) })
			} else {
				box.Children(func() { ui.Image(c, a.verification).Size(246, 86).Fit(ui.Contain) })
			}
			input := ui.TextInput(c.Key("code"), &a.code).Label("验证码").Placeholder("输入图片中的字符").FontSize(17).Height(44).Radius(10).Disabled(busy).OnSubmit(a.begin)
			if a.focusCode && !busy {
				input.Focus()
				a.focusCode = false
			}
			ui.Row(c).Gap(8).Children(func() {
				if handoff {
					label(c, "人工验证  /  CLI 接管", 14, green)
					return
				}
				ui.Checkbox(c.Key("manual"), &a.manual, "手动作答").Disabled(busy)
				ui.Spacer(c)
				if a.manual {
					label(c, "可交给 CLI", 12, green)
				} else {
					label(c, "AI 自动作答", 12, muted)
				}
			})
			ui.Spacer(c)
			caption := "开始答题"
			if handoff {
				caption = "验证并交回 CLI"
			}
			action(c, caption, busy || a.account.Level != 6 || len(a.selected) == 0 || strings.TrimSpace(a.code) == "" || a.verification == nil, a.begin)
			if a.account.Level != 6 {
				label(c, "需 Lv.6 账号", 12, red)
			} else if handoff {
				label(c, "验证将开始新一轮试炼", 12, muted).TextAlign(ui.Center)
			} else if a.manual {
				label(c, "通过验证后停在第一题", 12, muted).TextAlign(ui.Center)
			} else {
				label(c, "开始后将调用模型并提交答案", 12, muted).TextAlign(ui.Center)
			}
		})
	})
}

func (a *desktop) toggle(name string) {
	a.notice = ""
	a.failed = false
	if i := slices.Index(a.selected, name); i >= 0 {
		a.selected = slices.Delete(a.selected, i, i+1)
	} else if len(a.selected) < 3 {
		a.selected = append(a.selected, name)
	} else {
		a.fail("最多选 3 个分类，请先取消一个")
		return
	}
	if a.mid != "" && len(a.verifyIDs) == 0 {
		e, err := core.Open()
		if err == nil && e.Auth.MID == a.mid {
			err = e.SavePreferences(a.selected)
		}
		if err != nil {
			a.fail("分类偏好保存失败，请稍后重试")
		}
	}
}

func (a *desktop) tile(c *ui.Context, cat bili.Category) {
	on := slices.Contains(a.selected, cat.Name)
	el := ui.Column(c.Key(cat.ID)).Grow(1).Basis(0).Height(108).Center().Gap(6).Radius(14).Role(ui.RoleButton).Label(cat.Name).Focusable().Cursor(ui.CursorPointer).Disabled(a.busy != "")
	bg, border, fg, weight := white, line, ink, float32(1)
	if el.Hovered() {
		border = coral
		bg = ui.Hex("#FFFAF7")
	}
	if on {
		bg, border, fg, weight = tint, coral, red, 2
	}
	el.Background(bg).Border(weight, border).OnClick(func() { a.toggle(cat.Name) }).Children(func() {
		ui.Image(c, a.icon(cat.Name)).Size(48, 48)
		name := cat.Name
		if on {
			name = "✓ " + name
		}
		label(c, name, 14, fg).FontWeight(600)
	})
}

func (a *desktop) welcome(c *ui.Context) {
	a.bannerView(c, "从这里开始试炼", "用哔哩哔哩手机客户端扫码登录，答题需要 Lv.6 账号。")
	card(c).Center().Padding(54).Children(func() {
		label(c, "连接哔哩哔哩账号", 21, ink).Bold()
		ui.Row(c).Gap(16).Children(func() {
			small(c, "重新同步", a.busy != "", a.reload)
			action(c, "扫码登录", a.busy != "", a.login)
		})
	})
}

func (a *desktop) loginView(c *ui.Context) {
	card(c).Center().Padding(44).Children(func() {
		label(c, "打开哔哩哔哩扫一扫", 22, ink).Bold()
		ui.Image(c, a.qr).Size(256, 256)
		label(c, "扫码后请在手机上确认登录", 14, muted)
	})
}

func (a *desktop) requestExit() bool {
	if a.verified || a.exiting {
		return false
	}
	a.askLogout = false
	a.askExit = true
	return true
}

func (a *desktop) confirmations(c *ui.Context) {
	if a.askExit {
		msg := "已保存的设置和答题记录会保留。"
		switch {
		case len(a.verifyIDs) > 0:
			msg = "退出将取消本次验证，命令行会停止等待。"
		case a.updater.open && a.updater.release != nil && a.cancel != nil:
			msg = "退出将中断本次更新。"
		case a.page == replayPage && a.replay.running:
			msg = "退出将停止模拟，未完成的结果可能无法保存。"
		case a.busy != "" && a.question.ID != 0:
			msg = "退出将停止后续作答，已发送的答案仍可能计分。"
		case a.page == 2:
			draft := a.draft
			draft.APIKey = a.config.APIKey
			if a.key != "" || a.clearKey || draft != a.config {
				msg = "模型设置中未保存的更改会丢失。"
			}
		}
		if ui.AlertDialogWith(c, &a.askExit, "确定退出硬核试炼？", msg, ui.AlertButton{Label: "继续使用"}, ui.AlertButton{Label: "确认退出", Destructive: true}) == 1 {
			a.exiting = true
			if a.cancel != nil {
				a.cancel()
				if a.updater.open {
					return
				}
			}
			if a.win != nil {
				mygo.App.Quit()
			}
		}
	} else if a.askLogout {
		if ui.AlertDialogWith(c, &a.askLogout, "确定退出登录？", "仅退出本应用的哔哩哔哩账号，重新登录需要扫码。", ui.AlertButton{Label: "保持登录"}, ui.AlertButton{Label: "退出账号", Destructive: true}) == 1 {
			a.logout()
		}
	} else if a.updater.open {
		a.updateDialog(c)
	}
}
