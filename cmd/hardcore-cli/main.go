package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
	"bili-hardcore-gui/internal/llm"
	"github.com/skip2/go-qrcode"
)

const usage = "hardcore-cli status | models [--url URL] | check-model | login | categories | verify --categories 2,6 | prepare | start --categories 2,6 | question | submit --id N --choice 1 | run [--limit 1..100] [--model ID] [--url URL] | result | history | replay [--limit 1..100] [--offset N] [--model ID] [--url LOCAL] [--thinking off|low|medium|high|max] [--preview] [--dry-run | --compare]"

type options struct {
	command                  string
	modelURL, model          string
	ids                      []int
	id                       int64
	choice, limit, offset    int
	thinking                 string
	preview, dryRun, compare bool
}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return options{command: "help"}, nil
	}
	o.command = args[0]
	fs := flag.NewFlagSet(o.command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var categories string
	switch o.command {
	case "--help", "-h", "help":
		o.command = "help"
	case "models":
		fs.StringVar(&o.modelURL, "url", "", "模型服务地址（匿名查询）")
	case "status", "check-model", "login", "categories", "prepare", "question", "history", "result":
	case "start", "verify":
		fs.StringVar(&categories, "categories", "", "分类编号")
	case "submit":
		fs.Int64Var(&o.id, "id", 0, "题目 ID")
		fs.IntVar(&o.choice, "choice", 0, "选项序号")
	case "run", "replay":
		fs.StringVar(&o.modelURL, "url", "", "本次使用的免密本地网关")
		fs.StringVar(&o.model, "model", "", "仅本次使用的模型")
		if o.command == "replay" {
			fs.IntVar(&o.limit, "limit", 10, "最多回放题数")
			fs.IntVar(&o.offset, "offset", 0, "跳过的记录数")
			fs.StringVar(&o.thinking, "thinking", "", "思考强度")
			fs.BoolVar(&o.preview, "preview", false, "输出模型单行预览")
			fs.BoolVar(&o.dryRun, "dry-run", false, "查看样本，不调用模型")
			fs.BoolVar(&o.compare, "compare", false, "只查看同组统计")
		} else {
			fs.IntVar(&o.limit, "limit", 100, "最多提交题数")
		}
	default:
		return o, errors.New("未知命令")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{command: "help"}, nil
		}
		return o, errors.New("参数无效")
	}
	if o.command == "models" && fs.NFlag() > 0 && strings.TrimSpace(o.modelURL) == "" {
		return o, errors.New("--url 不可留空")
	}
	if fs.NArg() != 0 {
		return o, errors.New("不接受额外参数")
	}
	switch o.command {
	case "start", "verify":
		seen := map[int]bool{}
		for _, raw := range strings.Split(categories, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || id <= 0 || seen[id] || len(o.ids) == 3 {
				return o, errors.New("请通过 --categories 提供 1 到 3 个不同的正整数")
			}
			seen[id] = true
			o.ids = append(o.ids, id)
		}
	case "submit":
		if o.id <= 0 || o.choice <= 0 {
			return o, errors.New("请提供正整数 --id 和从 1 开始的 --choice")
		}
	case "run", "replay":
		if o.command == "replay" {
			if err := validateReplay(o, fs); err != nil {
				return o, err
			}
		}

		if o.modelURL != "" && strings.TrimSpace(o.model) == "" {
			return o, errors.New("指定网关时请同时提供 --model")
		}
		if o.limit < 1 || o.limit > 100 {
			return o, errors.New("--limit 范围为 1 到 100")
		}
	}
	return o, nil
}

type output struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}
type cli struct {
	*core.Engine
	in  io.Reader
	out *json.Encoder
}

func (c *cli) emit(status, msg string, data any) error {
	return c.out.Encode(output{status, msg, data})
}

func main() { os.Exit(execute(os.Args[1:], os.Stdin, os.Stdout)) }
func execute(args []string, in io.Reader, out io.Writer) int {
	c := cli{in: in, out: json.NewEncoder(out)}
	o, err := parse(args)
	if err != nil {
		c.emit("usage", err.Error(), usage)
		return 2
	}
	if o.command == "help" {
		c.emit("help", "命令用法", usage)
		return 0
	}
	if o.command != "models" || o.modelURL == "" {
		c.Engine, err = core.Open()
		if err != nil {
			c.emit("error", "无法加载本地配置，请检查配置目录和文件格式", nil)
			return 1
		}
	}
	switch o.command {
	case "prepare", "start", "submit", "run", "login":
		unlock, err := core.Lock(c.Dir)
		if err != nil {
			c.emit("busy", "无法取得操作锁，请检查其他实例和目录权限", nil)
			return 5
		}
		defer unlock()

		c.Engine, err = core.Open()
		if err != nil {
			c.emit("error", "无法重新读取本地配置", nil)
			return 1
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err = c.dispatch(ctx, o)
	if errors.Is(err, core.ErrFinished) {
		err = c.result(ctx, "finished", "本轮已结束")
		if err != nil && !errors.Is(err, context.Canceled) {
			c.emit("error", "本轮已结束，查询成绩失败，请稍后运行 result", nil)
			return 1
		}
	}
	if err == nil {
		return 0
	}
	var api *bili.APIError
	switch {
	case errors.Is(err, context.Canceled):
		c.emit("cancelled", "已中止，请先核对当前进度再继续", nil)
		return 130
	case errors.Is(err, errLogin) || errors.As(err, &api) && api.Code == -101:
		c.emit("login_required", "请先运行 login 并在手机上扫码确认", nil)
		return 3
	case errors.Is(err, core.ErrCaptcha) || errors.As(err, &api) && api.Code == 41051:
		c.emit("captcha_required", "请运行 verify 或 prepare 并由本人输入验证码", nil)
		return 4
	case bili.IsUnavailable(err):
		if member, _ := c.B.SeniorMember(ctx); member {
			c.emit("already_member", "当前账号已是硬核会员", nil)
			return 0
		}
		c.emit("unavailable", "当前无法开始新试炼，请查看成绩和剩余机会", nil)
		return 7
	case errors.Is(err, errVerificationCancelled):
		c.emit("verification_cancelled", "已关闭验证窗口，请重新运行 verify", nil)
		return 4
	case errors.Is(err, errModel):
		c.emit("model_required", "请在桌面应用中补全模型设置", nil)
		return 6
	default:
		c.emit("error", err.Error(), nil)
		return 1
	}
}

var (
	errLogin                 = errors.New("尚未登录")
	errModel                 = errors.New("模型设置不完整")
	errVerificationCancelled = errors.New("已取消验证")
)

func (c *cli) dispatch(ctx context.Context, o options) error {
	switch o.command {
	case "status":
		return c.emit("status", "本地状态", map[string]any{
			"auth_saved": c.Auth.AccessToken != "", "model_configured": llm.Validate(c.Config) == nil,
			"history_count": len(c.History), "categories": c.Categories})
	case "replay":
		return c.replay(ctx, o)
	case "history":
		return c.emit("history", "本地作答记录", c.History)
	case "models":
		cfg := llm.Config{BaseURL: o.modelURL}
		if o.modelURL == "" {
			cfg = c.Config
		}
		ids, err := llm.ListModels(ctx, cfg)
		if err != nil {
			return err
		}
		return c.emit("models", "可用模型", ids)
	case "check-model":
		if llm.Validate(c.Config) != nil {
			return errModel
		}
		if err := llm.TestConnection(ctx, c.Config); err != nil {
			return err
		}
		return c.emit("connected", "模型列表中已找到所选模型", nil)
	case "login":
		return c.login(ctx)
	}
	if c.Auth.AccessToken == "" {
		return errLogin
	}
	switch o.command {
	case "verify":
		if member, _ := c.B.SeniorMember(ctx); member {
			return c.emit("already_member", "当前账号已是硬核会员", nil)
		}
		if err := c.verify(ctx, o.ids); err != nil {
			return err
		}
	case "result":
		return c.result(ctx, "result", "试炼成绩")
	case "categories":
		cats, err := c.B.Categories(ctx)
		if err != nil {
			return err
		}
		return c.emit("categories", "可选分类", cats)
	case "prepare":
		return c.prepare(ctx)
	case "start":
		if err := c.start(ctx, o.ids); err != nil {
			return err
		}
	case "run":
		c.Config = runConfig(c.Config, o)
		return c.run(ctx, o.limit)
	}
	q, err := c.Current(ctx)
	if err != nil {
		return err
	}
	if o.command == "submit" {
		if o.id != q.ID {
			return errors.New("题目已变化，请重新运行 question")
		}
		if o.choice > len(q.Answers) {
			return errors.New("选项超出范围")
		}
		entry, err := c.Submit(ctx, q, o.choice-1)
		if err != nil {
			return err
		}
		return c.emit("submitted", "已提交", entry)
	}
	return c.question(q)
}

func (c *cli) question(q bili.Question) error {
	answers := make([]string, len(q.Answers))
	for i, a := range q.Answers {
		answers[i] = a.Text
	}
	return c.emit("question", "当前题目", map[string]any{"id": q.ID, "num": q.Num, "question": q.Text, "options": answers})
}

func runConfig(cfg llm.Config, o options) llm.Config {
	if o.modelURL != "" {
		cfg.BaseURL = o.modelURL
		cfg.APIKey = ""
		cfg.ExtraJSON = ""
		cfg.EnableThinking = false
	}
	if o.model != "" {
		cfg.Model = strings.TrimSpace(o.model)
	}
	return cfg
}

func (c *cli) run(ctx context.Context, limit int) error {
	if err := llm.Validate(c.Config); err != nil {
		return errModel
	}
	var lastID int64
	for i := 0; i < limit; i++ {
		q, err := c.Current(ctx)
		if err != nil {
			return err
		}
		if q.ID == lastID {
			return errors.New("题目尚未更新，已停止以免重复提交")
		}
		entry, err := c.Auto(ctx, q)
		if err != nil {
			return err
		}
		if err := c.emit("submitted", "已提交", entry); err != nil {
			return err
		}
		if q.Num >= 100 {
			return core.ErrFinished
		}
		lastID = q.ID
		if i+1 < limit && !c.Config.EnableFastMode {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return c.emit("limit_reached", "已达到本次提交上限", map[string]int{"count": limit})
}

func (c *cli) login(ctx context.Context) error {
	qr, err := c.B.LoginQR(ctx)
	if err != nil {
		return err
	}
	img, err := qrcode.Encode(qr.URL, qrcode.Medium, 320)
	if err != nil {
		return errors.New("无法生成二维码")
	}
	path := filepath.Join(c.Dir, "cli-login.png")
	if err = os.WriteFile(path, img, 0600); err != nil {
		return errors.New("无法保存登录二维码")
	}
	defer os.Remove(path)
	if err = c.emit("scan_required", "请本人用 B 站手机客户端扫码确认", map[string]string{"image": path}); err != nil {
		return err
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	timeout := time.NewTimer(180 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("扫码超时，请重新登录")
		case <-ticker.C:
			auth, err := c.B.PollLogin(ctx, qr.Code)
			if errors.Is(err, bili.ErrPending) {
				continue
			}
			if err != nil {
				return err
			}
			if err = c.SaveAuth(auth); err != nil {
				return err
			}
			return c.emit("logged_in", "已保存登录状态", nil)
		}
	}
}

func (c *cli) prepare(ctx context.Context) error {
	cap, err := c.B.Captcha(ctx)
	if err != nil {
		return err
	}
	imagePath := filepath.Join(c.Dir, "cli-captcha.png")

	img, _, err := image.Decode(bytes.NewReader(cap.Image))
	if err != nil {
		return errors.New("无法解码验证码图片")
	}
	var b bytes.Buffer
	if err = png.Encode(&b, img); err != nil {
		return errors.New("无法生成验证码图片")
	}
	if err = c.SaveChallenge(cap.Token); err != nil {
		return errors.New("无法保存验证状态")
	}
	if err = os.WriteFile(imagePath, b.Bytes(), 0600); err != nil {
		_, _ = c.TakeChallenge()
		return errors.New("无法保存验证码图片")
	}
	return c.emit("captcha_ready", "请本人打开图片，运行 start 并在标准输入键入验证码", map[string]string{"image": imagePath})
}

func (c *cli) start(ctx context.Context, ids []int) error {
	token, err := c.TakeChallenge()
	if err != nil {
		return core.ErrCaptcha
	}
	defer os.Remove(filepath.Join(c.Dir, "cli-captcha.png"))
	if err = c.emit("input_required", "请输入本人看到的验证码并按回车", nil); err != nil {
		return err
	}
	result := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(c.in)
		if scanner.Scan() {
			result <- strings.TrimSpace(scanner.Text())
		} else {
			result <- ""
		}
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case code := <-result:
		if code == "" {
			return errors.New("标准输入未收到验证码")
		}
		return c.Start(ctx, code, token, ids)
	}
}

func (c *cli) result(ctx context.Context, status, message string) error {
	r, err := c.B.Result(ctx)
	if err != nil {
		return err
	}
	return c.emit(status, message, r)
}

func desktopPath(dir string) string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(dir, "Hardcore.exe")
	case "darwin":
		if filepath.Base(dir) == "Resources" && filepath.Base(filepath.Dir(dir)) == "Contents" {
			return filepath.Join(filepath.Dir(dir), "MacOS", "Hardcore")
		}
	case "linux":
		if _, err := os.Stat(filepath.Join(dir, "Hardcore")); errors.Is(err, os.ErrNotExist) {
			return filepath.Join(dir, "hardcore")
		}
	}
	return filepath.Join(dir, "Hardcore")
}

func (c *cli) verify(ctx context.Context, ids []int) error {
	exe, err := os.Executable()
	if err != nil {
		return errors.New("无法定位应用目录")
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	cmd := exec.CommandContext(ctx, desktopPath(filepath.Dir(exe)), "--verify", strings.Join(parts, ","))
	return c.waitVerification(ctx, cmd)
}

func (c *cli) waitVerification(ctx context.Context, cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("无法启动验证窗口，请检查桌面程序路径：" + cmd.Path)
	}

	if err := c.emit("verification_pending", "请本人在桌面窗口中完成验证", nil); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	err := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 4 {
			return errVerificationCancelled
		}
		return errors.New("验证窗口异常退出，请检查登录和当前试炼状态")
	}
	refreshed, err := core.Open()
	if err != nil {
		return errors.New("验证结束，但无法重新读取本地状态")
	}
	c.Engine = refreshed
	if c.Auth.AccessToken == "" {
		return errLogin
	}
	return nil
}
