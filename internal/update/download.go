package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var client = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) >= 8 || req.URL.Scheme != "https" || (host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
			return errors.New("更新地址重定向异常")
		}
		return nil
	},
}

func get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Repository+"/releases/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法连接 GitHub，请检查网络后重试")
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		if res.StatusCode == http.StatusNotFound {
			return nil, errors.New("GitHub 暂未提供更新文件")
		}
		return nil, fmt.Errorf("GitHub 请求失败（HTTP %d）", res.StatusCode)
	}
	return res, nil
}

func Check(ctx context.Context, current string) (*Release, error) {
	return check(ctx, current, publicKey)
}

func check(ctx context.Context, current, key string) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := get(ctx, "latest/download/update.json")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	const limit = 64 << 10
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(b) > limit {
		return nil, errors.New("无法读取更新清单")
	}
	m, err := verify(b, key)
	if err != nil {
		return nil, err
	}
	return m.selectRelease(current, Target())
}

type installation struct {
	dir      string
	dest     string
	original os.FileInfo
	keepWork bool
}

func (r *Release) DownloadAndInstall(ctx context.Context, current string, progress func(int64, float64)) error {
	if r.name != assetName(r.Version, Target()) || !newer(r.Version, current) {
		return errors.New("更新包与当前版本或平台不匹配")
	}
	app, err := prepareInstall()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(app.dir, ".hardcore-update-*")
	if err != nil {
		return fmt.Errorf("无法创建更新目录，请检查安装位置是否可写：%w", err)
	}
	path := filepath.Join(work, r.name)
	defer func() {
		if !app.keepWork {
			os.RemoveAll(work)
		}
	}()
	if err := r.download(ctx, path, progress); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return app.install(ctx, path)
}

func (r *Release) download(ctx context.Context, path string, progress func(int64, float64)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stalled := time.AfterFunc(45*time.Second, func() { cancel(errors.New("下载超时，请重试")) })
	defer stalled.Stop()
	res, err := get(ctx, "download/"+r.Version+"/"+r.name)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
	defer res.Body.Close()
	if res.ContentLength >= 0 && res.ContentLength != r.Size {
		return errors.New("更新包大小与清单不符")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	writer := io.MultiWriter(f, h)
	body := io.LimitReader(res.Body, r.Size+1)
	buf := make([]byte, 64<<10)
	last := time.Now()
	var total, previous int64
	for {
		n, err := body.Read(buf)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if n > 0 {
			stalled.Reset(45 * time.Second)
			if _, writeErr := writer.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
			total += int64(n)
			if elapsed := time.Since(last); elapsed >= 200*time.Millisecond && total < r.Size && progress != nil {
				progress(total, float64(total-previous)/elapsed.Seconds())
				previous, last = total, time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("下载中断，请重试")
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total != r.Size || !bytes.Equal(h.Sum(nil), r.digest) {
		return errors.New("更新包校验失败，已取消安装")
	}
	if progress != nil {
		progress(total, float64(total-previous)/max(time.Since(last), time.Millisecond).Seconds())
	}
	return nil
}
