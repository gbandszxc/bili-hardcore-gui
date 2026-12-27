package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"bili-hardcore-gui/internal/bili"
)

// Mock all HTTP calls in memory. These tests must remain serial as they replace
// the process transport for both the Bilibili and the Chat Completions clients.
type mockTransport func(*http.Request) string

func (m mockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(rec, m(r))
	return rec.Result(), nil
}

func mockEngine(t *testing.T, mock mockTransport) *Engine {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = mock
	t.Cleanup(func() { http.DefaultTransport = original })
	e, err := openAt(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e.Config.BaseURL = "https://model.invalid/v1"
	e.Config.APIKey = "dummy"
	return e
}

func TestStartProtectsEarlierHistoryOnFailure(t *testing.T) {
	attempts := 0
	e := mockEngine(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/senior/v1/category":
			return `{"code":0,"data":{"categories":[{"id":2,"name":"知识"}]}}`
		case "/x/senior/v1/captcha/submit":
			attempts++
			if attempts == 1 {
				return `{"code":41051,"message":"验证码未通过"}`
			}
			return `{"code":0}`
		default:
			t.Fatalf("unexpected endpoint %s", r.URL.Path)
			return ""
		}
	})
	e.History = []Entry{{Num: 10, Score: 8}}
	e.Categories = []string{"历史"}
	if err := e.Start(t.Context(), "ABCD", "t", []int{8}); err == nil || attempts != 0 {
		t.Fatal("stale selection sent")
	}
	if err := e.Start(t.Context(), "ABCD", "t", []int{2}); err == nil || len(e.History) != 1 || e.Categories[0] != "历史" {
		t.Fatal("failed captcha should not reset previous history")
	}
	if err := e.Start(t.Context(), "EFGH", "t2", []int{2}); err != nil {
		t.Fatal(err)
	}
	loaded, err := openAt(e.Dir, t.TempDir())
	if err != nil || len(loaded.History) != 0 || !reflect.DeepEqual(loaded.Categories, []string{"知识"}) {
		t.Fatalf("new quiz state not saved: %v", err)
	}
}

func TestQuestionStates(t *testing.T) {
	body := `{"code":41051,"message":"请验证"}`
	e := mockEngine(t, func(*http.Request) string { return body })
	if _, err := e.Current(t.Context()); !errors.Is(err, ErrCaptcha) {
		t.Fatal(err)
	}
	body = `{"code":0,"data":{"question_num":101}}`
	if _, err := e.Current(t.Context()); !errors.Is(err, ErrFinished) {
		t.Fatal(err)
	}
	body = `{"code":-101,"message":"登录过期"}`
	var api *bili.APIError
	if _, err := e.Current(t.Context()); !errors.As(err, &api) || api.Code != -101 {
		t.Fatalf("login error incorrectly mapped: %v", err)
	}
}

func TestAutoCompletesPendingSubmissionOnPause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sequence []string
	e := mockEngine(t, func(r *http.Request) string {
		sequence = append(sequence, r.URL.Path)
		switch r.URL.Path {
		case "/x/senior/v1/question":
			return `{"code":0,"data":{"id":42,"question_num":1,"question":"选择乙","answers":[{"ans_text":"甲","ans_hash":"one"},{"ans_text":"乙","ans_hash":"two"}]}}`
		case "/v1/chat/completions":
			if r.URL.Host != "model.invalid" || r.Header.Get("Authorization") != "Bearer dummy" {
				t.Fatal("incorrect model destination")
			}
			return `{"choices":[{"message":{"content":"2"}}]}`
		case "/x/senior/v1/answer/submit":
			if r.PostFormValue("ans_hash") != "two" || r.PostFormValue("id") != "42" || r.Header.Get("Authorization") != "" {
				t.Fatal("incorrect answer or leaked credentials")
			}
			cancel()
			return `{"code":0}`
		case "/x/senior/v1/answer/result":
			if r.Context().Err() != nil {
				t.Fatal("canceled score read after submit")
			}
			return `{"code":0,"data":{"score":1}}`
		default:
			t.Fatalf("unexpected endpoint %s", r.URL.Path)
			return ""
		}
	})
	q, err := e.Current(ctx)
	if err != nil {
		t.Fatal(err)
	}
	item, err := e.Auto(ctx, q)
	if err != nil || !item.Correct || item.Answer != "乙" || item.Score != 1 {
		t.Fatalf("score accounting: %v", err)
	}
	loaded, err := openAt(e.Dir, t.TempDir())
	if err != nil || !reflect.DeepEqual(loaded.History, []Entry{item}) {
		t.Fatalf("history mismatch: %v", err)
	}
	if _, err = e.Submit(ctx, q, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("sent a canceled answer %v", err)
	}
	if len(sequence) != 4 {
		t.Fatalf("unexpected extra calls: %v", sequence)
	}
}

func TestUncertainSubmissionDoesNotReplayOrInventScore(t *testing.T) {
	count := 0
	e := mockEngine(t, func(r *http.Request) string {
		count++
		if strings.HasSuffix(r.URL.Path, "/answer/result") {
			return `{"code":-503,"message":"查分失败"}`
		}
		return `{"code":0}`
	})
	e.History = []Entry{{Num: 1, Score: 1}}
	q := bili.Question{ID: 90, Num: 2, Answers: []bili.Answer{{Text: "A", Hash: "a"}}}
	if _, err := e.Submit(t.Context(), q, 0); err == nil || count != 2 || len(e.History) != 1 {
		t.Fatal("unexpected replay or incorrect local score")
	}
}
