// Package bili implements the Bilibili account and senior quiz API.
package bili

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	api       = "https://api.bilibili.com"
	senior    = api + "/x/senior/v1/"
	passport  = "https://passport.bilibili.com/x/passport-tv-login/qrcode/"
	appKey    = "783bbb7264451d82"
	appSecret = "2653583c8873dea268ab9386918b1d65"
)

type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	if e.Code == 41099 {
		return "当前无法开始新的试炼，请查看会员状态或稍后再试"
	}
	if e.Message == "" || e.Message == strconv.Itoa(e.Code) {
		return "B 站暂时无法处理请求，请稍后重试"
	}
	return "B 站提示：" + e.Message
}

type Auth struct {
	AccessToken string `json:"access_token"`
	CSRF        string `json:"csrf"`
	MID         string `json:"mid"`
	Cookie      string `json:"cookie"`
}

type Client struct {
	auth   Auth
	http   *http.Client
	mu     sync.Mutex
	ticket string
}

func New(auth Auth) *Client {
	return &Client{auth: auth, http: &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// B 站应用接口要求对按键名排序的查询串签名，空格按 %20 编码。
func signed(params url.Values) string {
	params.Set("appkey", appKey)
	params.Set("ts", strconv.FormatInt(time.Now().Unix(), 10))
	query := strings.ReplaceAll(params.Encode(), "+", "%20")
	return fmt.Sprintf("%s&sign=%x", query, md5.Sum([]byte(query+appSecret)))
}

func (c *Client) call(ctx context.Context, method, endpoint string, params url.Values, dest any) error {
	var body string
	if params != nil {
		encoded := signed(params)
		if method == http.MethodGet {
			endpoint += "?" + encoded
		} else {
			body = encoded
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
	if err != nil {
		return errors.New("B 站请求地址无效")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 BiliDroid/1.12.0 (bbcallen@gmail.com)")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("x-bili-metadata-legal-region", "CN")
	req.Header.Set("x-bili-aurora-eid", "")
	req.Header.Set("x-bili-aurora-zone", "")
	if params == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	} else if strings.HasPrefix(endpoint, passport) {
		c.mu.Lock()
		req.Header.Set("x-bili-ticket", c.ticket)
		c.mu.Unlock()
	} else {
		req.Header.Set("x-bili-mid", c.auth.MID)
		req.Header.Set("Cookie", c.auth.Cookie)
	}
	data, err := c.fetch(req)
	if err != nil {
		return err
	}
	var envelope struct {
		Code    *int            `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Code == nil {
		return fmt.Errorf("B 站 %s 没有返回有效的 JSON 响应", req.URL.Path)
	}
	if *envelope.Code != 0 {
		msg := strings.TrimSpace(envelope.Message)
		if msg == "" || len(msg) > 320 || strings.ContainsAny(msg, "\r\n<>") {
			msg = "请求未成功"
		}
		for _, secret := range []string{c.auth.AccessToken, c.auth.CSRF, c.auth.Cookie, params.Get("auth_code"), params.Get("bili_token")} {
			if secret != "" {
				msg = strings.ReplaceAll(msg, secret, "***")
			}
		}
		return &APIError{*envelope.Code, msg}
	}
	if dest != nil && (string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, dest) != nil) {
		return fmt.Errorf("B 站 %s 响应数据格式异常", req.URL.Path)
	}
	return nil
}

// 只重试幂等读取。POST 超时后不能确定服务端是否已接收。
func (c *Client) fetch(req *http.Request) ([]byte, error) {
	ctx := req.Context()
	for attempt := 0; ; attempt++ {
		resp, err := c.http.Do(req)
		if ctx.Err() != nil {
			if resp != nil {
				resp.Body.Close()
			}
			return nil, ctx.Err()
		}
		var timeout net.Error
		retry := errors.As(err, &timeout) && timeout.Timeout()
		if err == nil {
			retry = resp.StatusCode >= 502 && resp.StatusCode <= 504
		}
		if req.Method == http.MethodGet && retry && attempt < 2 {
			if resp != nil {
				resp.Body.Close()
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second << attempt):
				continue
			}
		}
		if err != nil {
			// url.Error 可能包含带 access_key 的完整查询串。
			if retry {
				return nil, fmt.Errorf("B 站 %s 请求超时", req.URL.Path)
			}
			return nil, fmt.Errorf("无法连接 B 站 %s，请检查网络", req.URL.Path)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("B 站 %s 返回 HTTP %d", req.URL.Path, resp.StatusCode)
		}
		const limit = 2 << 20
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(data) > limit {
			return nil, errors.New("读取 B 站响应失败")
		}
		return data, nil
	}
}

func IsUnavailable(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Code == 41099
}
