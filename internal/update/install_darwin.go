package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func prepareInstall() (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{}, err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") || exe != filepath.Join(app, "Contents", "MacOS", "Hardcore") ||
		strings.HasPrefix(app, "/Volumes/") || strings.Contains(app, "/AppTranslocation/") {
		return installation{}, errors.New("请先将 Hardcore.app 拖到应用程序目录，再从那里启动更新")
	}
	info, err := os.Lstat(app)
	if err != nil || !info.IsDir() {
		return installation{}, errors.New("找不到应用程序目录")
	}
	return installation{dir: filepath.Dir(app), dest: app, original: info}, nil
}

func (app *installation) install(ctx context.Context, path string) error {
	mount, err := os.MkdirTemp("", "hardcore-dmg-*")
	if err != nil {
		return err
	}
	defer os.Remove(mount)
	if err := exec.Command("/usr/bin/hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mount, path).Run(); err != nil {
		return errors.New("无法挂载更新镜像")
	}
	defer exec.Command("/usr/bin/hdiutil", "detach", mount).Run()
	src := filepath.Join(mount, "Hardcore.app")
	stage := filepath.Join(filepath.Dir(path), "Hardcore.app")
	if err := exec.CommandContext(ctx, "/usr/bin/ditto", src, stage).Run(); err != nil {
		return errors.New("复制新版应用失败")
	}
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", stage).Run(); err != nil {
		return errors.New("新版应用签名校验失败")
	}
	return app.exchangeAndLaunch(ctx, stage, exec.Command("/usr/bin/open", "-n", app.dest).Run)
}

func exchange(a, b string) error {
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
