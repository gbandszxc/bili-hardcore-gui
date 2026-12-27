package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"bili-hardcore-gui/internal/update"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed github.svg
var githubSVG []byte

var githubIcon = ui.MustParseSVG(githubSVG)
var previewUpdate func(*desktop) *ui.Content
var updateTarget = strings.NewReplacer(
	"windows-", "Windows ", "macos-", "macOS ", "linux-", "Linux ",
	"arm64", "ARM64", "universal", "Universal",
).Replace(update.Target())

type updatePanel struct {
	open     bool
	release  *update.Release
	err      error
	received int64
	speed    float64
}

type updateJob func(context.Context, *update.Release, func(int64, float64)) (*update.Release, error)

func currentVersion() string {
	return "v" + strings.TrimPrefix(mygo.App.Version(), "v")
}

func runUpdate(ctx context.Context, release *update.Release, progress func(int64, float64)) (*update.Release, error) {
	if release == nil {
		return update.Check(ctx, currentVersion())
	}
	return release, release.DownloadAndInstall(ctx, currentVersion(), progress)
}

func (a *desktop) startUpdate(release *update.Release) {
	if a.busy != "" || a.cancel != nil || a.exiting || len(a.verifyIDs) > 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.updater = updatePanel{open: true, release: release}
	job := runUpdate
	if a.simulateUpdate != nil {
		job = a.simulateUpdate
	}
	go func() {
		defer cancel()
		result, err := job(ctx, release, func(received int64, speed float64) {
			a.win.Update(func() {
				a.updater.received, a.updater.speed = received, speed
			})
		})
		a.win.Update(func() {
			a.cancel = nil
			switch {
			case a.exiting:
				mygo.App.Quit()
			case errors.Is(err, context.Canceled):
				a.updater = updatePanel{}
			case err != nil:
				a.updater.err = err
			case release != nil && a.simulateUpdate == nil:
				a.exiting = true
				mygo.App.Quit()
			default:
				a.updater.release = result
			}
		})
	}()
}

func (a *desktop) updateControls(c *ui.Context) {
	small(c, "检查更新", a.busy != "", func() { a.startUpdate(nil) })
	source := ui.Row(c.Key("github")).Size(38, 38).Radius(10).Center().Role(ui.RoleButton).
		Label("在 GitHub 查看源码").Tooltip("在 GitHub 查看源码").Focusable().Cursor(ui.CursorPointer)
	if source.Hovered() {
		source.Background(line)
	}
	source.OnClick(func() {
		if err := mygo.Shell.OpenExternal(update.Repository); err != nil {
			a.fail("无法打开浏览器，请访问 " + update.Repository)
		}
	}).Children(func() { ui.Image(c, githubIcon).Size(28, 28) })
}

func (a *desktop) updateDialog(c *ui.Context) {
	u := &a.updater
	r := u.release
	running := a.cancel != nil
	title := "已是最新版本"
	switch {
	case u.err != nil && r == nil:
		title = "检查更新失败"
	case u.err != nil:
		title = "更新失败"
	case running && r == nil:
		title = "正在检查更新"
	case running && u.received >= r.Size:
		title = "校验通过，正在启动安装"
	case running:
		title = "正在下载 " + r.Version
	case r != nil:
		title = "发现新版本 " + r.Version
	case a.simulateUpdate != nil && u.received > 0:
		title = "下载预览完成"
	}
	open := true
	ui.DialogBase(c.Key("update"), &open, func(back, panel ui.Element) {
		back.Background(ink.Alpha(0.36))
		panel.Width(436).Padding(26).Gap(18).Radius(20).Background(white).Label(title).
			Shadow(0, 12, 34, 0, ink.Alpha(0.16))
		ui.Row(c).Gap(14).Children(func() {
			ui.Image(c, a.icon("logo")).Size(44, 44)
			ui.Column(c).Gap(5).Grow(1).Children(func() {
				label(c, title, 20, ink).Bold()
				label(c, "硬核试炼 "+currentVersion()+"    ·    "+updateTarget, 13, muted)
			})
			if a.simulateUpdate != nil {
				label(c, "预览", 13, red).Bold().Padding(5, 10).Background(tint).Radius(8)
			}
		})
		switch {
		case u.err != nil:
			label(c, u.err.Error(), 14, red).MaxLines(5)
		case running && r == nil:
			ui.Progress(c, -1).Label("检查更新")
		case running:
			u.downloadProgress(c)
		case r != nil:
			hint := "下载并校验完成后将退出应用并启动安装。请先保存未完成的更改。"
			if a.simulateUpdate != nil {
				hint = "仅展示进度和速度，不会实际下载或安装。"
			}
			label(c, fmt.Sprintf("安装包 %.1f MB，%s", float64(r.Size)/1e6, hint), 14, muted).LineHeight(1.5)
		}
		ui.Row(c).Gap(10).Children(func() {
			ui.Spacer(c)
			closePanel := func() { u.open = false }
			switch {
			case running && r == nil:
				small(c, "取消检查", false, a.cancel)
			case running:
				small(c, "取消下载", u.received >= r.Size, a.cancel)
			case u.err != nil:
				small(c, "关闭", false, closePanel)
				action(c, "重试", false, func() { a.startUpdate(r) })
			case r != nil:
				small(c, "稍后再说", false, closePanel)
				action(c, "下载并安装", false, func() { a.startUpdate(r) })
			default:
				small(c, "关闭", false, closePanel)
			}
		})
	})
	if !open && !running {
		u.open = false
	}
}

func (u updatePanel) downloadProgress(c *ui.Context) {
	total := u.release.Size
	fraction := float64(u.received) / float64(total)
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Children(func() {
			label(c, fmt.Sprintf("%.1f / %.1f MB", float64(u.received)/1e6, float64(total)/1e6), 14, ink)
			ui.Spacer(c)
			label(c, fmt.Sprintf("%d%%", int(100*fraction)), 14, red).Bold()
		})
		ui.Progress(c, fraction).Label("下载进度").Height(9)
		speed := fmt.Sprintf("%.1f MB/s", u.speed/1e6)
		if u.speed < 1e6 {
			speed = fmt.Sprintf("%.0f KB/s", u.speed/1e3)
		}
		label(c, speed, 13, muted)
	})
}
