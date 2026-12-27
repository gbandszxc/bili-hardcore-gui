package bili

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type QR struct {
	URL  string `json:"url"`
	Code string `json:"auth_code"`
}

var ErrPending = errors.New("等待扫码确认")

type Account struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
}

func (c *Client) LoginQR(ctx context.Context) (QR, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("XgwSnGZ1p"))
	mac.Write([]byte("ts" + ts))
	query := url.Values{
		"key_id": {"ec02"}, "hexsign": {hex.EncodeToString(mac.Sum(nil))},
		"context[ts]": {ts}, "csrf": {""},
	}
	var data struct{ Ticket string }
	err := c.call(ctx, http.MethodPost, api+"/bapis/bilibili.api.ticket.v1.Ticket/GenWebTicket?"+query.Encode(), nil, &data)
	if err != nil {
		return QR{}, err
	}
	if data.Ticket == "" {
		return QR{}, errors.New("B 站没有返回登录凭据")
	}
	c.mu.Lock()
	c.ticket = data.Ticket
	c.mu.Unlock()
	var qr QR
	err = c.call(ctx, http.MethodPost, passport+"auth_code", url.Values{"local_id": {"0"}}, &qr)
	if err != nil {
		return QR{}, err
	}
	if qr.Code == "" || qr.URL == "" {
		return QR{}, errors.New("二维码信息不完整")
	}
	return qr, nil
}

func (c *Client) PollLogin(ctx context.Context, code string) (Auth, error) {
	var data struct {
		Token   string      `json:"access_token"`
		MID     json.Number `json:"mid"`
		Cookies struct {
			Items []struct{ Name, Value string } `json:"cookies"`
		} `json:"cookie_info"`
	}
	err := c.call(ctx, http.MethodPost, passport+"poll", url.Values{"auth_code": {code}, "local_id": {"0"}}, &data)
	if err != nil {
		var e *APIError
		if errors.As(err, &e) && (e.Code == 86039 || e.Code == 86101 || e.Code == 86090) {
			return Auth{}, ErrPending
		}
		return Auth{}, err
	}
	auth := Auth{AccessToken: data.Token, MID: data.MID.String()}
	var pairs []string
	for _, cookie := range data.Cookies.Items {
		if cookie.Name == "bili_jct" {
			auth.CSRF = cookie.Value
		}
		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}
	auth.Cookie = strings.Join(pairs, ";")
	if auth.AccessToken == "" || auth.MID == "" || auth.CSRF == "" {
		return Auth{}, errors.New("登录信息不完整，请重新扫码")
	}
	return auth, nil
}

func (c *Client) Account(ctx context.Context) (Account, error) {
	var account Account
	err := c.call(ctx, http.MethodGet, "https://app.bilibili.com/x/v2/account/myinfo", url.Values{"access_key": {c.auth.AccessToken}}, &account)
	return account, err
}

// SeniorMember checks the current badge independently of historical quiz scores.
func (c *Client) SeniorMember(ctx context.Context) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"/x/web-interface/nav", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Cookie", c.auth.Cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	data, err := c.fetch(req)
	if err != nil {
		return false, err
	}
	var nav struct {
		Code int
		Data struct {
			MID    json.Number
			Senior *int `json:"is_senior_member"`
		}
	}
	if json.Unmarshal(data, &nav) != nil || nav.Code != 0 || nav.Data.Senior == nil || nav.Data.MID.String() != c.auth.MID {
		return false, errors.New("未能确认当前账号的硬核会员身份")
	}
	return *nav.Data.Senior == 1, nil
}
