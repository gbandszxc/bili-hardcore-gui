package main

import (
	"bili-hardcore-gui/internal/llm"
	"cmp"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"unicode"
)

type providerPreset struct{ name, address, model string }

// Keep the full address so selecting the existing DeepSeek preset still uses
// a credential bound to the same endpoint imported from the Rust app.
var presets = []providerPreset{
	{"DeepSeek", "https://api.deepseek.com/v1/chat/completions", "deepseek-flash"},
	{"硅基流动", "https://api.siliconflow.cn/v1/chat/completions", "deepseek-ai/DeepSeek-V4.1-Flash"},
	{"智谱", "https://open.bigmodel.cn/api/paas/v4/chat/completions", "glm-5.3"},
	{"OpenAI", "https://api.openai.com/v1/chat/completions", "gpt-6-luna"},
	{"Grok", "https://api.x.ai/v1/chat/completions", "grok-4.7"},
	{"Magpie", magpieURL, ""},
	{"自定义", "", ""},
}

func providerName(address string) string {
	normalize := func(s string) string { return strings.TrimSuffix(strings.TrimRight(s, "/"), "/chat/completions") }
	for _, p := range presets {
		if normalize(address) == normalize(p.address) {
			return p.name
		}
	}
	return "自定义"
}

func (a *desktop) usePreset(name string) {
	for _, p := range presets {
		if name == p.name {
			a.selectEndpoint(p.address, false)
			a.draft.Model = p.model
			if p.address == magpieURL {
				a.fetchModels()
			}
			return
		}
	}
}

func (a *desktop) providers(c *ui.Context, busy bool) {
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.name
	}
	ui.Row(c).Gap(8).Children(func() {
		label(c, "服务商", 14, muted).SingleLine()
		if ui.Select(c.Key("providers"), &a.provider, names).Label("选择服务商").Height(38).Grow(1).Basis(0).Radius(9).Disabled(busy).Changed() {
			a.usePreset(a.provider)
		}
		small(c, "Magpie 本机", busy, func() { a.usePreset("Magpie") })
		small(c, "自定义接口", busy, func() { a.usePreset("自定义") })
		small(c, "当前配置", busy, func() { a.selectEndpoint(a.config.BaseURL, true) })
	})
}

// Rank a contiguous substring before an ordered subsequence. Ignore delimiters,
// so "ds v4", "DSV4" and "ds-v4" can all find deepseek-ai/DeepSeek-V4.
func compactID(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, value)
}
func matches(options []string, query string) []string {
	q := compactID(query)
	if q == "" {
		return options
	}
	type match struct {
		name string
		rank int
	}
	var hits []match
	for _, name := range options {
		id := compactID(name)
		score := 0
		switch {
		case id == q:
			score = -1
		case strings.HasPrefix(id, q):
			score = 0
		case strings.Contains(id, q):
			score = 1
		default:
			pos := 0
			for _, r := range q {
				offset := strings.IndexRune(id[pos:], r)
				if offset < 0 {
					pos = -1
					break
				}
				pos += offset + len(string(r))
			}
			if pos < 0 {
				continue
			}
			score = 2 + pos
		}
		hits = append(hits, match{name, score})
	}
	slices.SortStableFunc(hits, func(x, y match) int { return cmp.Compare(x.rank, y.rank) })
	result := make([]string, len(hits))
	for i, h := range hits {
		result[i] = h.name
	}
	return result
}

func (a *desktop) picker(c *ui.Context, busy bool) {
	modelPicker(c, busy, a.models, &a.search, &a.draft.Model)
}

func modelPicker(c *ui.Context, busy bool, models []string, search, model *string) {
	box := ui.ComboboxBase(c.Key("list"), search)
	hint := "搜索名称或缩写，如 ds v4"
	if *model != "" {
		hint = *model
	}
	in := box.Input.Label("可用模型").Placeholder(hint).AutoComplete(ui.AutoCompleteList).Grow(1).Basis(0).Height(42).Radius(10).FontSize(15).Padding(8, 12).Background(paper).Disabled(busy)
	if in.Focused() {
		in.Border(1, coral)
	} else {
		in.Border(1, line)
	}
	box.Popup(func(panel ui.Element) {
		panel.Padding(5).Radius(12).Background(white).Border(1, line).Shadow(0, 4, 18, 0, ui.RGBA(27, 32, 53, .12))
		list := matches(models, *search)
		if len(list) == 0 {
			label(c, "没有匹配项，可切换为手动输入", 14, muted).Padding(10)
			return
		}
		ui.Scroll(c).Height(float32(min(6, len(list)) * 35)).Children(func() {
			for _, id := range list {
				item := box.Item(id).Height(35).Padding(7, 10).Radius(7)
				col := ink
				if item.Highlighted() {
					item.Background(coral)
					col = white
				} else if id == *model {
					item.Background(tint)
					col = red
				}
				item.Children(func() { label(c, id, 14, col).SingleLine() })
			}
		})
	})
	if selected, ok := box.Chosen(); ok {
		*model = selected
		*search = ""
	} else if !box.Open() && !in.Focused() {
		*search = ""
	}
}

func (a *desktop) depth(c *ui.Context, busy bool) {
	depthPicker(c, busy, a.provider, &a.draft, true)
}

func depthPicker(c *ui.Context, busy bool, provider string, cfg *llm.Config, showFast bool) {
	ui.Row(c).Gap(6).Children(func() {
		label(c, "思考深度", 14, muted).SingleLine()
		for _, opt := range []struct{ title, value string }{{"关闭", ""}, {"低", "low"}, {"中", "medium"}, {"高", "high"}, {"最高", "max"}} {
			if provider == "DeepSeek" && opt.value == "medium" {
				continue
			}
			if (provider == "硅基流动" || provider == "智谱") && opt.value != "" {
				if opt.value != "high" {
					continue
				}
				opt.title = "开启"
			}
			current := cfg.ReasoningEffort
			if !cfg.EnableThinking {
				current = ""
			} else if current == "" || provider == "DeepSeek" && current == "medium" || provider == "硅基流动" || provider == "智谱" {
				current = "high"
			}
			btn := ui.Button(c.Key(opt.title), opt.title).Width(52).Padding(4, 6).Height(34).FontSize(14).Radius(9).Disabled(busy)
			if current == opt.value {
				btn.Background(tint).Border(1, coral).TextColor(red).Bold()
			}
			if btn.Clicked() {
				cfg.EnableThinking = opt.value != ""
				cfg.ReasoningEffort = opt.value
			}
		}
		if showFast {
			ui.Spacer(c)
			ui.Checkbox(c.Key("fast"), &cfg.EnableFastMode, "快速答题").Disabled(busy)
		}
	})
}

func (a *desktop) advancedSettings(c *ui.Context, busy bool) {
	title := "展开高级设置"
	if a.advanced {
		title = "收起高级设置"
	}
	ui.Row(c).Gap(10).Children(func() {
		small(c, title, busy, func() { a.advanced = !a.advanced })
		if strings.TrimSpace(a.draft.ExtraJSON) != "" && !a.advanced {
			label(c, "已自定义", 12, green)
		}
		ui.Spacer(c)
		small(c, "测试连接", busy, func() { a.settings(true) })
		action(c, "保存设置", busy, func() { a.settings(false) })
	})
	if a.advanced {
		label(c, "高级参数 · JSON 对象，覆盖同名参数，留空恢复默认", 13, muted)
		ui.TextArea(c.Key("json"), &a.draft.ExtraJSON).Label("高级参数").Placeholder(`{"temperature": 0.2, "top_p": 0.9}`).Font("Consolas").FontSize(15).Height(102).Padding(10).Radius(10).Disabled(busy)
	}
}
