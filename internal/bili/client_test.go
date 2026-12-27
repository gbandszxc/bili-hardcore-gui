package bili

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}

func testClient(rt transportFunc) *Client {
	c := New(Auth{AccessToken: "private-token", CSRF: "private-csrf", MID: "171", Cookie: "SESSDATA=private-session"})
	c.http.Transport = rt
	return c
}

func TestCaptchaPair(t *testing.T) {
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	count := 0
	c := testClient(func(r *http.Request) (*http.Response, error) {
		count++
		switch r.URL.Path {
		case "/x/senior/v1/captcha":
			if r.URL.Query().Get("access_key") != "private-token" || r.URL.Query().Get("sign") == "" {
				t.Fatal("missing auth")
			}
			return response(200, `{"code":0,"data":{"token":"pair-1","url":"http://api.bilibili.com/sample?image=1"}}`)
		case "/sample":
			if r.URL.Scheme != "https" || r.Header.Get("Cookie") != "" || r.URL.Query().Get("image") != "1" {
				t.Fatal("image request")
			}
			return response(200, original.String())
		case "/x/senior/v1/captcha/submit":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.PostForm.Get("bili_code") != "aBcD" || r.PostForm.Get("bili_token") != "pair-1" || r.PostForm.Get("ids") != "4,6" || r.PostForm.Has("web_location") {
				t.Fatal("form mismatch")
			}
			return response(200, `{"code":41051,"message":"用户答题验证码未通过"}`)
		}
		t.Fatal("unexpected endpoint")
		return nil, nil
	})
	cap, err := c.Captcha(t.Context())
	if err != nil || !bytes.Equal(cap.Image, original.Bytes()) {
		t.Fatalf("bad image %v", err)
	}
	err = c.SubmitCaptcha(t.Context(), " aBcD ", cap.Token, []int{4, 6})
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.Code != 41051 || count != 3 {
		t.Fatalf("submission %v, count %d", err, count)
	}
}

func TestQuizReadRetry(t *testing.T) {
	count := 0
	c := testClient(func(r *http.Request) (*http.Response, error) {
		count++
		if count == 1 {
			return response(504, "<html>")
		}
		return response(200, `{"code":0,"data":{"id":99,"question_num":1,"question":"练习","answers":[{"ans_text":"甲","ans_hash":"a"},{"ans_text":"乙","ans_hash":"b"}]}}`)
	})
	q, err := c.Question(t.Context())
	if err != nil || q.ID != 99 || q.Num != 1 || q.Answers[1].Hash != "b" || count != 2 {
		t.Fatalf("bad question %v", err)
	}
}

func TestQuizEnded(t *testing.T) {
	c := testClient(func(*http.Request) (*http.Response, error) {
		return response(200, `{"code":0,"data":{"question_num":101}}`)
	})
	q, err := c.Question(t.Context())
	if err != nil || q.Num != 101 {
		t.Fatalf("bad end marker %v", err)
	}
}

func TestSubmitOnce(t *testing.T) {
	count := 0
	c := testClient(func(r *http.Request) (*http.Response, error) {
		count++
		if r.PostFormValue("ans_text") != "a + b" || r.PostFormValue("ans_hash") != "x" || r.PostFormValue("id") != "8" {
			t.Fatal("bad submission")
		}
		return response(504, "<html>private-token</html>")
	})
	err := c.SubmitAnswer(t.Context(), 8, Answer{Text: "a + b", Hash: "x"})
	if err == nil || !strings.Contains(err.Error(), "504") || strings.Contains(err.Error(), "private") || count != 1 {
		t.Fatalf("submission %v, count %d", err, count)
	}
}

func TestLogin(t *testing.T) {
	polls := 0
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" {
			t.Fatal("leaked previous auth")
		}
		if strings.HasSuffix(r.URL.Path, "GenWebTicket") {
			return response(200, `{"code":0,"data":{"ticket":"t1"}}`)
		}
		if r.Header.Get("x-bili-ticket") != "t1" {
			t.Fatal("ticket missing")
		}
		if strings.HasSuffix(r.URL.Path, "auth_code") {
			return response(200, `{"code":0,"data":{"auth_code":"qr1","url":"https://example.com"}}`)
		}
		if r.PostFormValue("auth_code") != "qr1" {
			t.Fatal("wrong poll")
		}
		polls++
		if polls == 1 {
			return response(200, `{"code":86039}`)
		}
		return response(200, `{"code":0,"data":{"mid":123,"access_token":"new","cookie_info":{"cookies":[{"name":"bili_jct","value":"csrf"}]}}}`)
	})
	qr, err := c.LoginQR(t.Context())
	if err != nil || qr.Code != "qr1" {
		t.Fatalf("bad QR %v", err)
	}
	if _, err := c.PollLogin(t.Context(), qr.Code); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	a, err := c.PollLogin(t.Context(), qr.Code)
	if err != nil || a.CSRF != "csrf" || a.MID != "123" || a.AccessToken != "new" {
		t.Fatalf("bad login %v", err)
	}
}

func TestCancelAndRedact(t *testing.T) {
	c := testClient(func(r *http.Request) (*http.Response, error) { return nil, errors.New(r.URL.String()) })
	_, err := c.Account(t.Context())
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("network error exposure")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Question(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation %v", err)
	}
}

func TestBadgeIsIndependentOfTrialLimit(t *testing.T) {
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/x/web-interface/nav" {
			if r.URL.RawQuery != "" || r.Header.Get("Cookie") == "" {
				t.Fatal("unexpected nav request")
			}
			return response(200, `{"code":0,"data":{"mid":171,"is_senior_member":1}}`)
		}
		return response(200, `{"code":41099,"message":"41099"}`)
	})
	_, err := c.Categories(t.Context())
	if !IsUnavailable(err) || strings.Contains(err.Error(), "41099") {
		t.Fatal(err)
	}
	ok, err := c.SeniorMember(t.Context())
	if err != nil || !ok {
		t.Fatal(err)
	}
}
