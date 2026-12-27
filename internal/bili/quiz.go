package bili

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Category struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Captcha struct {
	Token string
	Image []byte
}

type Answer struct {
	Text string `json:"ans_text"`
	Hash string `json:"ans_hash"`
}

type Question struct {
	ID      int64    `json:"id"`
	Num     int      `json:"question_num"`
	Text    string   `json:"question"`
	Answers []Answer `json:"answers"`
}

type Result struct {
	Score  int  `json:"score"`
	Chance int  `json:"chance"`
	Pass   bool `json:"pass"`
}

func (c *Client) params() url.Values {
	return url.Values{
		"access_key": {c.auth.AccessToken}, "csrf": {c.auth.CSRF},
		"disable_rcmd": {"0"}, "mobi_app": {"android"}, "platform": {"android"},
		"statistics":   {`{"appId":1,"platform":3,"version":"8.40.0","abtest":""}`},
		"web_location": {"333.790"},
	}
}

func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	var data struct {
		Categories []Category `json:"categories"`
	}
	if err := c.call(ctx, http.MethodGet, senior+"category", c.params(), &data); err != nil {
		return nil, err
	}
	if len(data.Categories) == 0 {
		return nil, errors.New("B 站未返回可选分类")
	}
	return data.Categories, nil
}

// 每轮只下载一次验证码原图。即便放大也应复用 Image，重复下载可能使已显示的图失效。
func (c *Client) Captcha(ctx context.Context) (Captcha, error) {
	var data struct{ URL, Token string }
	if err := c.call(ctx, http.MethodGet, senior+"captcha", c.params(), &data); err != nil {
		return Captcha{}, err
	}
	u, err := url.Parse(data.URL)
	if err != nil || u.User != nil || u.Host != "api.bilibili.com" || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "") || data.Token == "" {
		return Captcha{}, errors.New("B 站未提供支持的图片验证码")
	}
	u.Scheme = "https"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Captcha{}, errors.New("验证码地址异常")
	}
	req.Header.Set("Cache-Control", "no-cache")
	imageData, err := c.fetch(req)
	if err != nil {
		return Captcha{}, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(imageData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 2048 || cfg.Height > 2048 {
		return Captcha{}, errors.New("验证码图片异常，请刷新")
	}
	return Captcha{Token: data.Token, Image: imageData}, nil
}

func (c *Client) SubmitCaptcha(ctx context.Context, code, token string, ids []int) error {
	code = strings.TrimSpace(code)
	if code == "" || token == "" {
		return errors.New("请输入当前图片中的验证码")
	}
	if len(ids) < 1 || len(ids) > 3 {
		return errors.New("请选择 1 至 3 个分类")
	}
	var selected []string
	seen := map[int]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return errors.New("分类编号无效或重复")
		}
		seen[id] = true
		selected = append(selected, strconv.Itoa(id))
	}
	p := c.params()
	p.Del("web_location")
	p.Set("bili_code", code)
	p.Set("bili_token", token)
	p.Set("ids", strings.Join(selected, ","))
	p.Set("type", "bilibili")
	for _, k := range []string{"gt_challenge", "gt_seccode", "gt_validate"} {
		p.Set(k, "")
	}
	return c.call(ctx, http.MethodPost, senior+"captcha/submit", p, nil)
}

func (c *Client) Question(ctx context.Context) (Question, error) {
	var q Question
	if err := c.call(ctx, http.MethodGet, senior+"question", c.params(), &q); err != nil {
		return Question{}, err
	}
	// 第 101 题是上一轮结束的标记。调用方需要区分已结束和题目数据缺失。
	if q.Num > 100 {
		return q, nil
	}
	if q.ID <= 0 || q.Num <= 0 || q.Text == "" || len(q.Answers) < 2 {
		return Question{}, errors.New("B 站返回的题目或选项不完整")
	}
	for _, a := range q.Answers {
		if a.Text == "" || a.Hash == "" {
			return Question{}, errors.New("题目选项不完整，请重新取题")
		}
	}
	return q, nil
}

func (c *Client) SubmitAnswer(ctx context.Context, id int64, answer Answer) error {
	if id <= 0 || answer.Hash == "" || answer.Text == "" {
		return errors.New("题号或选项无效")
	}
	p := c.params()
	p.Set("id", strconv.FormatInt(id, 10))
	p.Set("ans_hash", answer.Hash)
	p.Set("ans_text", answer.Text)
	return c.call(ctx, http.MethodPost, senior+"answer/submit", p, nil)
}

func (c *Client) Result(ctx context.Context) (Result, error) {
	var result Result
	err := c.call(ctx, http.MethodGet, senior+"answer/result", c.params(), &result)
	return result, err
}
