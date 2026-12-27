package main

import (
	"bili-hardcore-gui/internal/bili"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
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
	tt.Type("beta")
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
