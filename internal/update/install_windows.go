package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func prepareInstall() (installation, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return installation{}, err
	}
	dir := filepath.Join(root, "BiliHardcoreGUI", "updates")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return installation{}, err
	}
	previous, _ := filepath.Glob(filepath.Join(dir, ".hardcore-update-*", "bili-hardcore-gui-*-setup.exe"))
	for _, path := range previous {
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > 24*time.Hour {
			if os.Remove(path) == nil {
				os.Remove(filepath.Dir(path))
			}
		}
	}
	return installation{dir: dir}, nil
}

func (app *installation) install(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := exec.Command(path).Start(); err != nil {
		return err
	}
	app.keepWork = true
	return nil
}
