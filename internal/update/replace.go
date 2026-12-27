//go:build darwin || linux

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
)

func sameFile(path string, expected os.FileInfo) bool {
	info, err := os.Lstat(path)
	return err == nil && os.SameFile(info, expected)
}

func (app *installation) exchangeAndLaunch(ctx context.Context, stage string, launch func() error) error {
	fresh, err := os.Lstat(stage)
	if err != nil {
		return err
	}
	if !sameFile(app.dest, app.original) {
		return errors.New("安装位置已变化，请重新检查更新")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := exchange(stage, app.dest); err != nil {
		return err
	}
	app.keepWork = true
	if !sameFile(stage, app.original) || !sameFile(app.dest, fresh) {
		return fmt.Errorf("安装位置发生变化，已保留备份：%s", stage)
	}
	if err := launch(); err != nil {
		if !sameFile(app.dest, fresh) || !sameFile(stage, app.original) || exchange(stage, app.dest) != nil {
			return fmt.Errorf("启动失败，旧版保留于 %s：%w", stage, err)
		}
		app.keepWork = false
		return fmt.Errorf("启动失败，已恢复旧版：%w", err)
	}
	app.keepWork = false
	return nil
}
