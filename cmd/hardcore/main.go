package main

import (
	appconfig "bili-hardcore-gui"
	"bili-hardcore-gui/internal/art"
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
	"bili-hardcore-gui/internal/llm"
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type desktop struct {
	updater                       updatePanel
	simulateUpdate                updateJob
	replay                        replayState
	localOnly                     bool
	win                           *mygo.Window
	askExit, askLogout, exiting   bool
	preview                       string
	verifyIDs                     []int
	verified, focusCode           bool
	senior, unavailable, advanced bool
	progress                      string
	modelStarted, stageStarted    time.Time
	provider, search              string
	draft                         llm.Config
	models                        []string
	customModel, clearKey         bool
	theme                         *ui.Theme
	icons                         map[string]*ui.Bitmap
	banner, verification, qr      *ui.Bitmap
	page                          int
	busy, notice                  string
	failed                        bool
	cancel                        context.CancelFunc
	account                       bili.Account
	mid                           string
	result                        bili.Result
	hasResult, logged, manual     bool
	categories                    []bili.Category
	selected                      []string
	token, code                   string
	config                        llm.Config
	key                           string
	history                       []core.Entry
	recordFilter                  recordFilter
	recordScroll                  ui.ScrollState
	recordLimit                   int
	answering                     bool
	choice                        int
	question                      bili.Question
	done                          bool
}

func newDesktop() *desktop {
	t := ui.LightTheme()
	t.Accent = coral
	t.AccentHover = ui.Hex("#dc4039")
	t.AccentPressed = ui.Hex("#c93836")
	t.Text = ink
	t.TextMuted = muted
	t.Border = line
	return &desktop{theme: t, icons: map[string]*ui.Bitmap{}, banner: ui.NewBitmap(art.Banner())}
}

func main() {
	if runtime.GOOS == "linux" && len(os.Args) > 1 && os.Args[1] == "--cli" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal("无法定位应用目录：", err)
		}
		cli := filepath.Join(filepath.Dir(exe), "hardcore-cli")
		log.Fatal(syscall.Exec(cli, append([]string{cli}, os.Args[2:]...), os.Environ()))
	}
	if mygo.App.Version() == "" {
		version, err := appconfig.Version()
		if err != nil || version == "" {
			log.Fatal("无法从 mygo.json 读取应用版本")
		}
		mygo.App.SetVersion(version)
	}
	a := newDesktop()
	content := ui.View(a.view)
	if len(os.Args) == 2 && os.Args[1] == "--preview-update" {
		if previewUpdate == nil {
			os.Exit(2)
		}
		content = previewUpdate(a)
	}
	if len(os.Args) == 2 && os.Args[1] == "--replay" {
		a.page = replayPage
	}
	if len(os.Args) == 3 && os.Args[1] == "--verify" {
		for _, part := range strings.Split(os.Args[2], ",") {
			id, err := strconv.Atoi(part)
			if err != nil || id < 1 || len(a.verifyIDs) >= 3 || slices.Contains(a.verifyIDs, id) {
				os.Exit(2)
			}
			a.verifyIDs = append(a.verifyIDs, id)
		}
		a.manual = true
	}
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "硬核试炼", Width: 1080, Height: 756, MinWidth: 900, MinHeight: 640, Content: content})
		a.win.OnClose(func(event *mygo.CloseEvent) {
			if a.requestExit() {
				event.PreventDefault()
				a.win.Invalidate()
			}
		})
		mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
			if !event.SessionEnding && a.requestExit() {
				event.PreventDefault()
				a.win.Invalidate()
			}
		})
		a.win.OnClosed(func() {
			if a.cancel != nil {
				a.cancel()
			}
		})
		if a.simulateUpdate != nil {
			return
		}
		if a.page == replayPage {
			a.loadLocalReplay()
		} else {
			a.reload()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if len(a.verifyIDs) > 0 && !a.verified {
		os.Exit(4)
	}
}

type change func()
type task func(context.Context, *core.Engine) (change, error)

func (a *desktop) start(label string, exclusive bool, work task) {
	if a.busy != "" || a.updater.open {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.busy = label
	a.cancel = cancel
	a.notice = ""
	a.failed = false
	mid := a.mid
	go func() {
		defer cancel()
		var apply change
		e, err := core.Open()
		var release func()
		if err == nil && exclusive {
			release, err = core.Lock(e.Dir)
			if err == nil {
				e, err = core.Open()
				if err == nil && mid != "" && mid != e.Auth.MID {
					err = errors.New("登录账号已更改，请先同步状态")
				}
			}
		}
		if err == nil {
			apply, err = work(ctx, e)
		}
		if release != nil {
			release()
		}
		a.win.Update(func() {
			a.busy = ""
			a.answering = false
			a.choice = 0
			a.replay.running = false
			a.progress = ""
			a.preview = ""
			a.cancel = nil
			if apply != nil {
				apply()
			}
			if errors.Is(err, context.Canceled) {
				a.notice = "已暂停，可以继续答题"
				if a.page == replayPage {
					a.notice = "已停止模拟，已完成的结果已保留"
				}
				a.failed = false
			} else if err != nil {
				a.fail(err.Error())
			}
		})
	}()
}

func (a *desktop) fail(msg string) { a.notice = msg; a.failed = true }
func (a *desktop) reload() {
	a.localOnly = false
	a.start("正在同步账号", false, func(ctx context.Context, e *core.Engine) (change, error) {
		logged := e.Auth.AccessToken != ""
		var account bili.Account
		var result bili.Result
		var cats []bili.Category
		var err, errorResult error
		var senior, blocked bool
		if logged {
			account, err = e.B.Account(ctx)
			if err == nil {
				senior, _ = e.B.SeniorMember(ctx)
				if !senior {
					cats, err = e.B.Categories(ctx)
					if bili.IsUnavailable(err) {
						blocked = true
						err = nil
					}
				}
				result, errorResult = e.B.Result(ctx)
			}
		}
		preferred := e.PreferredCategories()
		return func() {
			a.senior = senior
			a.unavailable = blocked
			a.config = e.Config
			a.replay = replayState{}
			a.selectEndpoint(e.Config.BaseURL, true)
			a.logged = logged && account.Level > 0
			a.account = account
			if a.mid != e.Auth.MID {
				a.filterRecords(allRecords)
			}
			a.mid = e.Auth.MID
			a.history = e.History
			if a.page == replayPage {
				a.initReplay()
				a.refreshReports()
			}
			a.result = result
			a.hasResult = logged && errorResult == nil && account.Level > 0
			a.categories = cats
			a.selected = nil
			for _, c := range cats {
				if slices.Contains(preferred, c.Name) && len(a.selected) < 3 {
					a.selected = append(a.selected, c.Name)
				}
			}
			a.clearCaptcha()
			if len(a.verifyIDs) > 0 && a.logged && err == nil && !senior && !blocked {
				a.selected = nil
				for _, cat := range cats {
					if slices.Contains(a.verifyIDs, cat.ID) {
						a.selected = append(a.selected, cat.Name)
					}
				}
				if len(a.selected) != len(a.verifyIDs) {
					a.fail("找不到指定分类，请重新选择")
				} else {
					a.captcha()
				}
				return
			}
			if errorResult != nil && err == nil {
				a.notice = "暂时无法获取成绩，仍可继续操作"
			}
		}, err
	})
}

func (a *desktop) clearCaptcha() {
	a.code = ""
	a.token = ""
	a.verification = nil
	a.focusCode = false
}
func (a *desktop) captcha() {
	a.clearCaptcha()
	a.start("正在获取图片", true, func(ctx context.Context, e *core.Engine) (change, error) {
		cp, err := e.B.Captcha(ctx)
		if err != nil {
			return nil, err
		}
		pic, err := ui.DecodeBitmap(cp.Image)
		return func() { a.verification = pic; a.token = cp.Token; a.focusCode = err == nil }, err
	})
}

func (a *desktop) login() {
	a.start("等待手机确认", true, func(ctx context.Context, e *core.Engine) (change, error) {
		qr, err := e.B.LoginQR(ctx)
		if err != nil {
			return nil, err
		}
		code, err := qrcode.New(qr.URL, qrcode.Medium)
		if err != nil {
			return nil, err
		}
		a.win.Update(func() { a.qr = ui.NewBitmap(code.Image(256)) })
		clear := func() { a.qr = nil }
		for range 90 {
			select {
			case <-ctx.Done():
				return clear, ctx.Err()
			case <-time.After(2 * time.Second):
			}
			auth, err := e.B.PollLogin(ctx, qr.Code)
			if errors.Is(err, bili.ErrPending) {
				continue
			}
			if err != nil {
				return clear, err
			}
			if err = e.SaveAuth(auth); err != nil {
				return clear, err
			}
			return func() { clear(); a.page = 0; a.question = bili.Question{}; a.done = false; a.reload() }, nil
		}
		return clear, errors.New("二维码已过期，请重新扫码")
	})
}

const magpieURL = "http://127.0.0.1:3425/v1"

func (a *desktop) selectEndpoint(address string, restore bool) {
	a.draft = a.config
	a.draft.APIKey = ""
	a.draft.BaseURL = address
	a.provider = providerName(address)
	a.advanced = false
	a.resetCatalog()
	if !restore {
		a.draft.EnableThinking = false
		a.draft.ExtraJSON = ""
		a.draft.ReasoningEffort = "high"
	}
	if restore {
		a.draft.Model = a.config.Model
	}
}

func (a *desktop) resetCatalog() {
	a.models = nil
	a.search = ""
	a.key = ""
	a.draft.Model = ""
	a.customModel = false
	a.clearKey = false
	a.notice = ""
	a.failed = false
}

func (a *desktop) candidate() llm.Config {
	cfg := a.draft
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.APIKey = strings.TrimSpace(a.key)
	if cfg.BaseURL == a.config.BaseURL && cfg.APIKey == "" && !a.clearKey {
		cfg.APIKey = a.config.APIKey
	}
	return cfg
}

func (a *desktop) fetchModels() {
	cfg := a.candidate()
	a.start("正在获取模型列表", false, func(ctx context.Context, e *core.Engine) (change, error) {
		models, err := llm.ListModels(ctx, cfg)
		if err == nil && len(models) == 0 {
			err = errors.New("服务返回了空列表")
		}
		if err != nil {
			return func() { a.customModel = true }, fmt.Errorf("%w。也可手动填写模型名称", err)
		}
		return func() {
			a.models = models
			a.search = ""
			a.customModel = false
			if !slices.Contains(models, a.draft.Model) {
				a.draft.Model = ""
			}
			if len(models) == 1 {
				a.draft.Model = models[0]
			}
			a.notice = fmt.Sprintf("获取到 %d 个模型，点击模型框可搜索", len(models))
		}, nil
	})
}

func (a *desktop) settings(test bool) {
	cfg := a.candidate()
	a.start("正在检查设置", false, func(ctx context.Context, e *core.Engine) (change, error) {
		if test {
			if err := llm.TestConnection(ctx, cfg); err != nil {
				return nil, err
			}
			return func() { a.notice = "连接正常，模型可用" }, nil
		}
		if err := e.SaveConfig(cfg); err != nil {
			return nil, err
		}
		return func() {
			a.key = ""
			a.clearKey = false
			a.replay = replayState{}
			a.config = cfg
			a.draft = cfg
			a.draft.APIKey = ""
			a.notice = "模型设置已保存"
		}, nil
	})
}

func (a *desktop) begin() {
	if a.busy != "" {
		return
	}
	if a.account.Level != 6 {
		a.fail("需 Lv.6 账号")
		return
	}
	if len(a.selected) == 0 {
		a.fail("请至少选一个分类")
		return
	}
	if a.token == "" || strings.TrimSpace(a.code) == "" {
		a.fail("请获取图片并填写验证码")
		return
	}
	if !a.manual {
		if err := llm.Validate(a.config); err != nil {
			a.fail(err.Error())
			return
		}
	}
	var ids []int
	for _, c := range a.categories {
		if slices.Contains(a.selected, c.Name) {
			ids = append(ids, c.ID)
		}
	}
	code, token, manual := a.code, a.token, a.manual
	handoff := len(a.verifyIDs) > 0
	a.clearCaptcha()
	a.start("正在验证", true, func(ctx context.Context, e *core.Engine) (change, error) {
		if err := e.Start(ctx, code, token, ids); err != nil {
			return nil, err
		}
		if handoff {
			return func() { a.verified = true; mygo.App.Quit() }, nil
		}
		a.win.Update(func() {
			a.result.Score = 0
			a.done = false
			a.replay = replayState{}
			a.history = nil
			a.filterRecords(allRecords)
			a.page = 0
			a.question = bili.Question{}
			a.notice = "验证通过"
		})
		return a.loop(ctx, e, manual, 0, -1)
	})
}

func (a *desktop) resume(manual bool, choice int) {
	id := a.question.ID
	a.start("正在取题", true, func(ctx context.Context, e *core.Engine) (change, error) { return a.loop(ctx, e, manual, id, choice) })
}

func (a *desktop) showQuestion(q bili.Question) {
	a.question = q
	a.choice = 0
	a.done = false
}

func (a *desktop) loop(ctx context.Context, e *core.Engine, manual bool, id int64, choice int) (change, error) {
	a.win.Update(func() { a.answering = true })
	var lastID int64
	for {
		q, err := e.Current(ctx)
		if errors.Is(err, core.ErrFinished) {
			r, err := e.B.Result(ctx)
			if err != nil {
				return nil, err
			}
			return func() {
				a.done = true
				a.question = bili.Question{}
				a.hasResult = true
				a.result = r
				a.history = e.History
			}, nil
		}
		if errors.Is(err, core.ErrCaptcha) {
			return func() { a.question = bili.Question{}; a.done = false }, err
		}
		if err != nil {
			return nil, err
		}
		if q.ID == lastID {
			return nil, errors.New("题目尚未更新，已停止以免重复提交")
		}
		lastID = q.ID
		show := func() { a.showQuestion(q) }
		if manual && choice < 0 {
			return show, nil
		}
		if choice >= 0 && q.ID != id {
			return show, errors.New("题目已变化，请重新选择")
		}
		idx := choice
		choice = -1
		isAuto := idx < 0
		a.win.Update(func() {
			show()
			a.busy = fmt.Sprintf("第 %d 题 · 正在作答", q.Num)
			a.progress = ""
			a.preview = ""
			if isAuto {
				a.modelStarted = time.Now()
				a.stageStarted = a.modelStarted
				a.progress = "正在连接模型服务"
			}
		})
		if isAuto {
			idx, err = e.Choose(ctx, q, func(stage string) {
				a.win.Update(func() { a.stageStarted = time.Now(); a.progress = stage })
			}, func(line string) {
				a.win.Update(func() { a.preview = line })
			})
			if err != nil {
				return nil, err
			}
		}
		a.win.Update(func() {
			a.choice = idx + 1
			if isAuto {
				a.stageStarted = time.Now()
				a.progress = fmt.Sprintf("已选择 %c，正在提交并核对得分", 'A'+idx)
			}
		})
		entry, err := e.Submit(ctx, q, idx)
		if err != nil {
			return nil, err
		}
		hist := slices.Clone(e.History)
		a.win.Update(func() {
			a.history = hist
			a.replay = replayState{}
			a.result.Score = entry.Score
			a.busy = "正在取题"
			if a.preview == "" {
				a.progress = ""
			}
		})
		if q.Num >= 100 {
			r, err := e.B.Result(ctx)
			return func() {
				a.question = bili.Question{}
				a.done = true
				if err == nil {
					a.result = r
					a.hasResult = true
				}
			}, err
		}
		wait := 1200 * time.Millisecond
		if e.Config.EnableFastMode {
			wait = 500 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return func() { a.question = bili.Question{} }, ctx.Err()
		case <-time.After(wait):
		}
	}
}
