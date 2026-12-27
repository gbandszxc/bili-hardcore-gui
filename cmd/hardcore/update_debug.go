//go:build debug

package main

import (
	"context"
	"errors"
	"time"

	"bili-hardcore-gui/internal/update"
	"github.com/egoist/mygo/ui"
)

func init() {
	previewUpdate = func(a *desktop) *ui.Content {
		mock := &update.Release{Version: "v1.2.0", Size: 24_000_000}
		a.updater = updatePanel{open: true, release: mock}
		a.simulateUpdate = func(ctx context.Context, r *update.Release, progress func(int64, float64)) (*update.Release, error) {
			if r == nil {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(1200 * time.Millisecond):
					return mock, nil
				}
			}
			tick := time.NewTicker(100 * time.Millisecond)
			defer tick.Stop()
			for n := 1; n <= 110; n++ {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-tick.C:
					if n <= 100 {
						progress(int64(n)*r.Size/100, float64(r.Size)/10)
					}
				}
			}
			return nil, nil
		}
		return ui.View(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Column(c).Fill().Center().Background(paper).Children(func() {
				card(c).Center().Children(func() {
					label(c, "检查更新预览", 22, ink).Bold()
					label(c, "仅使用模拟数据，不会下载、安装或退出应用。", 14, muted)
					ui.Row(c).Gap(10).Children(func() {
						action(c, "检查更新", false, func() { a.startUpdate(nil) })
						small(c, "已是最新", false, func() { a.updater = updatePanel{open: true} })
						small(c, "检查失败", false, func() {
							a.updater = updatePanel{open: true, err: errors.New("连接超时，请检查网络后重试。")}
						})
						small(c, "下载失败", false, func() {
							a.updater = updatePanel{open: true, release: mock, err: errors.New("下载中断，请重试。")}
						})
					})
				})
			})
			a.confirmations(c)
		})
	}
}
