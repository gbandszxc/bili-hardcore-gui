package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func prepareInstall() (installation, error) {
	p := os.Getenv("APPIMAGE")
	dir := os.Getenv("APPDIR")
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(p) || !filepath.IsAbs(dir) || filepath.Dir(exe) != filepath.Clean(dir) {
		return installation{}, errors.New("请从已保存的 AppImage 启动后再更新")
	}
	stat, err := os.Lstat(p)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0111 == 0 {
		return installation{}, errors.New("找不到可执行的 AppImage 文件")
	}
	return installation{dir: filepath.Dir(p), dest: p, original: stat}, nil
}

func (app *installation) install(ctx context.Context, path string) error {
	if err := os.Chmod(path, app.original.Mode().Perm()&0755); err != nil {
		return err
	}
	cmd := exec.Command(app.dest)
	cmd.Dir = filepath.Dir(app.dest)
	cmd.Env = append(os.Environ(), "APPIMAGE=", "APPDIR=")
	return app.exchangeAndLaunch(ctx, path, cmd.Start)
}

func exchange(a, b string) error {
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}
