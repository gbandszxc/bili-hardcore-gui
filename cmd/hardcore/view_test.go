package main

import (
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
	"time"
)

func fixture() *desktop {
	a := newDesktop()
	a.logged = true
	a.account = bili.Account{Name: "试炼玩家", Level: 6}
	a.result = bili.Result{Score: 79, Chance: 3}
	a.hasResult = true
	a.config.Model = "deepseek-flash"
	a.config.BaseURL = "https://api.deepseek.com/v1/chat/completions"
	for i, name := range []string{"动画/漫画", "知识", "影视", "音乐", "鬼畜", "文史", "游戏", "体育"} {
		a.categories = append(a.categories, bili.Category{ID: i + 1, Name: name})
	}
	return a
}

func TestSelection(t *testing.T) {
	a := fixture()
	tt := ui.NewTester(a.view, 1080, 756)
	for _, name := range []string{"知识", "文史", "音乐", "体育"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.selected) != 3 || !a.failed {
		t.Fatalf("limit: %v / %s", a.selected, a.notice)
	}
	if err := tt.Click("音乐"); err != nil {
		t.Fatal(err)
	}
	if len(a.selected) != 2 {
		t.Fatal(a.selected)
	}
	if path := os.Getenv("GUI_SNAPSHOT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"模型设置", "答题记录", "开始试炼", "手动作答"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if !a.manual {
		t.Error("manual mode disabled")
	}
}

func TestVerificationFocus(t *testing.T) {
	a := fixture()
	a.verifyIDs = []int{2, 6}
	a.manual = true
	a.selected = []string{"知识", "文史"}
	a.verification = a.icon("logo")
	a.token = "test-only"
	a.focusCode = true
	tt := ui.NewTester(a.view, 1080, 756)
	if !tt.Focused("验证码") {
		t.Fatal("verification input should own focus")
	}
	tt.Type("R39y")
	if a.code != "R39y" {
		t.Fatalf("input lost: %q", a.code)
	}
	if !tt.HasText("验证并交回 CLI") {
		t.Fatal(tt.Texts())
	}
	a.clearCaptcha()
	if a.token != "" || a.verification != nil || a.code != "" {
		t.Fatal("refresh retained old captcha state")
	}
}

func TestAnswerAndHistory(t *testing.T) {
	a := fixture()
	a.question = bili.Question{Num: 8, ID: 1, Text: "示例题目", Answers: []bili.Answer{{Text: "选项甲"}, {Text: "选项乙"}}}
	tt := ui.NewTester(a.view, 900, 640)
	if !tt.HasText("选项乙") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	if a.question.ID != 0 {
		t.Fatal("question still visible")
	}
}

func TestModelPicker(t *testing.T) {
	a := fixture()
	a.page = 2
	a.config.APIKey = "fake-private"
	a.selectEndpoint(magpieURL, false)
	if a.candidate().APIKey != "" {
		t.Fatal("cross-endpoint credential")
	}
	a.models = []string{"alpha-small", "beta-chat", "gamma-large"}
	tt := ui.NewTester(a.view, 1080, 756)
	if err := tt.Click("可用模型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bt ch")
	tt.Key(0, ui.KeyEnter)
	if a.draft.Model != "beta-chat" {
		t.Fatalf("model %q; %q", a.draft.Model, tt.Texts())
	}
	if path := os.Getenv("GUI_SNAPSHOT"); path != "" {
		f, err := os.Create(path + ".settings.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click("手动输入"); err != nil {
		t.Fatal(err)
	}
	if !a.customModel {
		t.Fatal("missing manual mode")
	}
	if err := tt.Click("当前配置"); err != nil {
		t.Fatal(err)
	}
	if a.candidate().APIKey != a.config.APIKey || a.draft.Model != a.config.Model {
		t.Fatal("cannot restore stored configuration")
	}
	if err := tt.Click("自定义接口"); err != nil {
		t.Fatal(err)
	}
	if a.candidate().APIKey != "" || a.draft.Model != "" || len(a.models) > 0 {
		t.Fatal("custom endpoint retained old state")
	}
}

func snap(t *testing.T, tt *ui.Tester, name string) {
	if path := os.Getenv("GUI_SNAPSHOT"); path != "" {
		f, err := os.Create(path + "." + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMembership(t *testing.T) {
	a := fixture()
	a.senior = true
	a.result.Score = 93
	a.result.Pass = true
	a.history = make([]core.Entry, 100)
	tt := ui.NewTester(a.view, 1080, 756)
	if !tt.HasText("你已是硬核会员") || tt.HasText("获取验证码") || !tt.HasText("93") {
		t.Fatal(tt.Texts())
	}
	snap(t, tt, "member")
	a.senior = false
	a.unavailable = true
	tt.Frame()
	if !tt.HasText("试炼暂不可用") || tt.HasText("你已是硬核会员") {
		t.Fatal(tt.Texts())
	}
	a.unavailable = false
	a.done = true
	tt.Frame()
	snap(t, tt, "finished")
}
func TestSettingsCompact(t *testing.T) {
	a := fixture()
	a.page = 2
	a.selectEndpoint(magpieURL, false)
	tt := ui.NewTester(a.view, 900, 640)
	if err := tt.Click("最高"); err != nil {
		t.Fatal(err)
	}
	if a.draft.ReasoningEffort != "max" || !a.draft.EnableThinking {
		t.Fatal("incorrect effort")
	}
	if err := tt.Click("展开高级设置"); err != nil {
		t.Fatal(err)
	}
	if !a.advanced {
		t.Fatal("closed")
	}
	snap(t, tt, "compact")
	wide := ui.NewTester(a.view, 1080, 756)
	snap(t, wide, "advanced")
	a.usePreset("硅基流动")
	tt.Frame()
	if a.draft.Model == "" || a.draft.BaseURL == "" || a.draft.APIKey != "" {
		t.Fatal("preset")
	}
}
func TestActivity(t *testing.T) {
	a := fixture()
	a.question = bili.Question{Num: 14, ID: 14, Text: "《史记》的作者是谁？", Answers: []bili.Answer{{Text: "司马迁"}, {Text: "司马光"}, {Text: "班固"}, {Text: "陈寿"}}}
	a.progress = "正在请求模型，等待响应"
	a.busy = "第 14 题 · 正在作答"
	a.result.Score = 12
	a.modelStarted = time.Now().Add(-2300 * time.Millisecond)
	a.stageStarted = a.modelStarted
	tt := ui.NewTester(a.view, 1080, 756)
	if !tt.HasText(a.progress) {
		t.Fatal(tt.Texts())
	}
	snap(t, tt, "activity")
	a.preview = "模型返回的示例文字，内容超过一行时只显示最近一段。"
	tt.Frame()
	if !tt.HasText(a.preview) {
		t.Fatal("preview not shown")
	}
	snap(t, tt, "live")
}

func TestPresetAndFuzzySearch(t *testing.T) {
	a := fixture()
	a.page = 2
	a.selectEndpoint(a.config.BaseURL, true)
	tt := ui.NewTester(a.view, 1080, 756)
	if err := tt.Click("选择服务商"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("硅基流动"); err != nil {
		t.Fatal(err)
	}
	if a.draft.Model == "" || a.provider != "硅基流动" || a.draft.BaseURL == a.config.BaseURL {
		t.Fatal("preset selection failed")
	}
	a.draft.Model = "alpha"
	a.models = []string{"alpha", "deepseek-ai/DeepSeek-V4.1-Flash", "qwen-test"}
	tt.Frame()
	if err := tt.Click("可用模型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("DS v4")
	tt.Key(0, ui.KeyEnter)
	if a.draft.Model != a.models[1] {
		t.Fatal("fuzzy selection failed")
	}
}

func TestCloseConfirmation(t *testing.T) {
	a := fixture()
	tt := ui.NewTester(a.view, 1080, 756)
	if !a.requestExit() {
		t.Fatal("close not intercepted")
	}
	tt.Frame()
	snap(t, tt, "exit")
	tt.Key(0, ui.KeyEscape)
	if a.askExit || a.exiting {
		t.Fatal("escape failed")
	}
	a.requestExit()
	tt.Frame()
	if err := tt.Click("继续使用"); err != nil {
		t.Fatal(err)
	}
	if a.exiting || a.askExit {
		t.Fatal("cancel failed")
	}
	a.requestExit()
	tt.Frame()
	if err := tt.Click("确认退出"); err != nil {
		t.Fatal(err)
	}
	if !a.exiting || a.requestExit() {
		t.Fatal("confirmation did not release close")
	}
	a.verified = true
	a.exiting = false
	if a.requestExit() {
		t.Fatal("successful CLI handoff must not ask to close")
	}
}

func TestLogoutCancel(t *testing.T) {
	a := fixture()
	a.page = 2
	tt := ui.NewTester(a.view, 1080, 756)
	if err := tt.Click("退出登录"); err != nil {
		t.Fatal(err)
	}
	if !a.askLogout {
		t.Fatal("expected logout confirmation")
	}
	tt.Key(0, ui.KeyEnter)
	if !a.logged || a.askLogout {
		t.Fatal("default action should cancel")
	}
}
