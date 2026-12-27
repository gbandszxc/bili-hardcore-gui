package main

import (
	"bili-hardcore-gui/internal/llm"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/core"
)

func TestParseFlags(t *testing.T) {
	tests := []struct {
		args string
		want options
	}{
		{"verify --categories 2,6", options{command: "verify", ids: []int{2, 6}}}, {"run", options{command: "run", limit: 100}},
		{"run --limit 1", options{command: "run", limit: 1}},
		{"start --categories 2,6", options{command: "start", ids: []int{2, 6}}},
		{"submit --choice 1 --id 12345678900", options{command: "submit", choice: 1, id: 12345678900}},
	}
	for _, tt := range tests {
		o, err := parse(strings.Fields(tt.args))
		if err != nil || !reflect.DeepEqual(o, tt.want) {
			t.Errorf("%s: got %+v, err=%v", tt.args, o, err)
		}
	}
}

func TestUsageDoesNotEchoSecret(t *testing.T) {
	for _, args := range []string{"submit --id 12", "submit --id 10 --choice 0", "run --limit 0", "run --limit 101", "start --categories 1,2,3,4", "start --categories 2,2", "start --categories 2 secret", "login --api-key secret", "unknown"} {
		var buf bytes.Buffer
		if got := execute(strings.Fields(args), strings.NewReader(""), &buf); got != 2 {
			t.Errorf("expected usage error, got %d", got)
		}
		var msg output
		if json.Unmarshal(buf.Bytes(), &msg) != nil || msg.Status != "usage" || strings.Contains(buf.String(), "secret") {
			t.Fatal("unexpected usage output")
		}
	}
}

func TestQuestionDoesNotExposeHashes(t *testing.T) {
	var out bytes.Buffer
	c := cli{out: json.NewEncoder(&out)}
	if err := c.question(bili.Question{ID: 117, Num: 2, Text: "问题", Answers: []bili.Answer{{Text: "甲", Hash: "secret"}}}); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || strings.Contains(out.String(), "secret") || !strings.Contains(out.String(), `"options":["甲"]`) {
		t.Fatal("unexpected question output")
	}
}

func TestCLIState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("USERPROFILE", dir)
	for _, tt := range []struct {
		command, status string
		exit            int
	}{{"status", "status", 0}, {"history", "history", 0}, {"question", "login_required", 3}, {"run", "login_required", 3}} {
		var buf bytes.Buffer
		if exit := execute([]string{tt.command}, strings.NewReader(""), &buf); exit != tt.exit {
			t.Errorf("%s returned %d", tt.command, exit)
		}
		var msg output
		if json.Unmarshal(buf.Bytes(), &msg) != nil || msg.Status != tt.status {
			t.Errorf("unexpected output: %s", buf.String())
		}
	}
}

func TestMissingChallenge(t *testing.T) {
	c := cli{Engine: &core.Engine{Dir: t.TempDir()}, in: strings.NewReader(""), out: json.NewEncoder(io.Discard)}
	if err := c.start(context.Background(), []int{2}); !errors.Is(err, core.ErrCaptcha) {
		t.Errorf("expected captcha error, got %v", err)
	}
}

type transport func(*http.Request) string

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	w := httptest.NewRecorder()
	_, _ = io.WriteString(w, f(r))
	return w.Result(), nil
}

func TestOfflineQuiz(t *testing.T) {
	// This test owns the environment and default client transport, so it must
	// run serially. All network traffic and profile data stay in the fixture.
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("USERPROFILE", dir)
	e, err := core.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err = e.SaveAuth(bili.Auth{MID: "7", AccessToken: "private"}); err != nil {
		t.Fatal(err)
	}
	started := false
	submitted := 0
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = transport(func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/senior/v1/captcha":
			return `{"code":0,"data":{"token":"secret","url":"https://api.bilibili.com/test.png"}}`
		case "/test.png":
			var buf bytes.Buffer
			if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 5, 5))); err != nil {
				t.Fatal(err)
			}
			return buf.String()
		case "/x/senior/v1/category":
			return `{"code":0,"data":{"categories":[{"id":2,"name":"知识"}]}}`
		case "/x/senior/v1/captcha/submit":
			if r.PostFormValue("bili_token") != "secret" || r.PostFormValue("bili_code") != "ABCD" || r.PostFormValue("ids") != "2" {
				t.Fatal("wrong challenge")
			}
			started = true
			return `{"code":0}`
		case "/x/senior/v1/question":
			if !started {
				return `{"code":41051}`
			}
			if submitted >= 100 {
				return `{"code":0,"data":{"question_num":101}}`
			}
			return fmt.Sprintf(`{"code":0,"data":{"question_num":%d,"id":%d,"question":"选择乙","answers":[{"ans_hash":"secret-A","ans_text":"甲"},{"ans_hash":"secret-B","ans_text":"乙"}]}}`, submitted+1, submitted+501)
		case "/v1/chat/completions":
			if r.Header.Get("Authorization") != "Bearer private-key" || r.URL.Host != "model.invalid" {
				t.Fatal("wrong model endpoint")
			}
			return `{"choices":[{"message":{"content":"2"}}]}`
		case "/x/senior/v1/answer/submit":
			if r.PostFormValue("ans_hash") != "secret-B" || r.PostFormValue("id") != fmt.Sprint(submitted+501) {
				t.Fatal("bad submission")
			}
			submitted++
			return `{"code":0}`
		case "/x/senior/v1/answer/result":
			return fmt.Sprintf(`{"code":0,"data":{"score":%d,"pass":%t,"chance":2}}`, submitted, submitted >= 60)
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
			return ""
		}
	})
	call := func(cmd string, exit int, status string) output {
		t.Helper()
		var buf bytes.Buffer
		if got := execute(strings.Fields(cmd), strings.NewReader("ABCD\n"), &buf); got != exit {
			t.Fatalf("%s exit %d; %s", cmd, got, buf.String())
		}
		for _, secret := range []string{"ABCD", "private", "secret"} {
			if strings.Contains(buf.String(), secret) {
				t.Fatal("secret in output")
			}
		}
		var msg output
		for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
			msg = output{}
			if err := json.Unmarshal(line, &msg); err != nil {
				t.Fatal(err)
			}
		}
		if msg.Status != status {
			t.Fatalf("%s unexpected status %s", cmd, msg.Status)
		}
		return msg
	}
	call("run", 6, "model_required")
	call("check-model", 6, "model_required")
	if err = e.SaveConfig(llm.Config{BaseURL: "https://model.invalid/v1", Model: "example", APIKey: "private-key", EnableFastMode: true}); err != nil {
		t.Fatal(err)
	}
	call("run", 4, "captcha_required")
	call("run --url 127.0.0.1:3425/v1 --model test", 4, "captcha_required")
	call("prepare", 0, "captcha_ready")
	call("start --categories 2", 0, "question")
	call("start --categories 2", 4, "captcha_required")
	call("submit --id 999 --choice 2", 1, "error")
	call("run --limit 2", 0, "limit_reached")
	if submitted != 2 {
		t.Fatal("limit ignored")
	}
	final := call("run", 0, "finished")
	result := call("result", 0, "result")
	if submitted != 100 || !reflect.DeepEqual(final.Data, result.Data) || !reflect.DeepEqual(result.Data, map[string]any{"score": float64(100), "pass": true, "chance": float64(2)}) {
		t.Fatalf("bad final result %v", final)
	}
	call("run", 0, "finished")
	history := call("history", 0, "history").Data.([]any)
	if len(history) != 100 {
		t.Fatal("missing entries")
	}
	// Replay the resulting local records through the same CLI entry point.
	requests := 0
	http.DefaultTransport = transport(func(r *http.Request) string {
		if r.URL.Host != "model.invalid" || r.URL.Path != "/v1/chat/completions" {
			t.Fatal("replay contacted Bilibili")
		}
		requests++
		if requests%4 == 0 {
			return `{"choices":[{"message":{"content":"1"}}]}`
		}
		return `{"choices":[{"message":{"content":"2"}}]}`
	})
	call("replay --limit 100 --dry-run", 0, "replay_plan")
	call("replay --compare --dry-run", 2, "usage")
	if requests != 0 {
		t.Fatal("unexpected network during plan")
	}
	stats := call("replay --limit 100", 0, "replay_finished").Data.(map[string]any)
	if stats["choice_scored"] != float64(100) || stats["accuracy"] != float64(75) || requests != 100 {
		t.Fatalf("wrong replay summary: %v", stats)
	}
	runs := call("replay --limit 100 --compare", 0, "replay_comparison").Data.(map[string]any)["runs"].([]any)
	if len(runs) != 1 || !reflect.DeepEqual(runs[0].(map[string]any)["stats"], stats) || requests != 100 {
		t.Fatal("unexpected replay comparison")
	}
	if !reflect.DeepEqual(history, call("history", 0, "history").Data) {
		t.Fatal("history was modified")
	}
}

func TestFakeGUI(t *testing.T) {
	switch os.Getenv("HARDCORE_CLI_TEST_GUI") {
	case "ok":
		os.Exit(0)
	case "close":
		os.Exit(4)
	case "wait":
		time.Sleep(15 * time.Second)
	}
}

func TestVerifyWait(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("USERPROFILE", dir)
	e, err := core.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err = e.SaveAuth(bili.Auth{MID: "7", AccessToken: "private"}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		mode string
		want error
	}{{"ok", nil}, {"close", errVerificationCancelled}, {"wait", context.Canceled}} {
		ctx, cancel := context.WithCancel(t.Context())
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFakeGUI$")
		cmd.Env = append(os.Environ(), "HARDCORE_CLI_TEST_GUI="+tt.mode)
		var buf bytes.Buffer
		c := cli{out: json.NewEncoder(&buf)}
		if tt.mode == "wait" {
			time.AfterFunc(time.Second/5, cancel)
		}
		err := c.waitVerification(ctx, cmd)
		cancel()
		if !errors.Is(err, tt.want) {
			t.Errorf("GUI %s returned %v", tt.mode, err)
		}
		if tt.mode == "ok" && (c.Engine == nil || c.Auth.MID != "7") {
			t.Error("profile not reloaded")
		}
		if !strings.Contains(buf.String(), "verification_pending") {
			t.Error("missing GUI event")
		}
	}
}

func TestCLIModels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("USERPROFILE", dir)
	e, err := core.Open()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/saved/models":
			if r.Header.Get("Authorization") != "Bearer secret-key" {
				t.Error("missing saved key")
			}
			io.WriteString(w, `{"data":[{"id":"test"},{"id":"echo secret-key"},{"id":"test"}]}`)
		case "/gateway/models":
			if r.Header.Get("Authorization") != "" {
				t.Error("leaked saved key")
			}
			io.WriteString(w, `{"data":[{"id":"test"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	err = e.SaveConfig(llm.Config{BaseURL: server.URL + "/saved", Model: "test", APIKey: "secret-key"})
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"models"}, {"models", "--url", server.URL + "/gateway"}} {
		var buf bytes.Buffer
		exit := execute(args, strings.NewReader(""), &buf)
		var out output
		if exit != 0 || json.Unmarshal(buf.Bytes(), &out) != nil || out.Status != "models" || !reflect.DeepEqual(out.Data, []any{"test"}) || strings.Contains(buf.String(), "secret-key") {
			t.Error("bad model output")
		}
	}
	if execute([]string{"models", "--url="}, strings.NewReader(""), io.Discard) != 2 {
		t.Fatal("empty override should fail")
	}
}

func TestTemporaryGatewayDoesNotInheritSecret(t *testing.T) {
	e := core.Engine{}
	e.Config.APIKey = "test-secret"
	e.Config.Model = "original"
	o, err := parse([]string{"run", "--url", "127.0.0.1:3425", "--model", "custom-id"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := runConfig(e.Config, o)
	if cfg.APIKey != "" || cfg.Model != "custom-id" || e.Config.Model != "original" {
		t.Fatal("unsafe gateway override")
	}
	if _, err = parse([]string{"run", "--url", "127.0.0.1:3425"}); err == nil {
		t.Fatal("missing model")
	}
}
