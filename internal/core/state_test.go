package core

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"bili-hardcore-gui/internal/bili"
)

func writeFixture(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyAndProtectedState(t *testing.T) {
	dir, old := t.TempDir(), t.TempDir()
	authJSON := `{"mid":"137","access_token":"old-token","cookie":"old-cookie","csrf":"old-csrf"}`
	writeFixture(t, old, "auth.json", authJSON)
	writeFixture(t, old, "openai_config.json", `{"base_url":"https://example.invalid/v1","model":"sample","api_key":"old-api-key","enable_fast_mode":true}`)
	writeFixture(t, old, "categories.json", `["知识","文史"]`)
	writeFixture(t, old, "history.json", `[{"num":43}]`)
	e, err := openAt(dir, old)
	if err != nil {
		t.Fatal(err)
	}
	if e.Auth.AccessToken != "old-token" || e.Auth.MID != "137" || e.Config.APIKey != "old-api-key" || !e.Config.EnableFastMode || !reflect.DeepEqual(e.Categories, []string{"知识", "文史"}) || len(e.History) != 0 {
		t.Fatal("legacy import should load settings and categories, excluding old trial progress")
	}
	cfg := e.Config
	cfg.APIKey = "new-api-key"
	if err = e.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	a := bili.Auth{MID: "147", AccessToken: "new-token", Cookie: "new-cookie", CSRF: "new-csrf"}
	if err = e.SaveAuth(a); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"auth.bin", "openai_config.bin"} {
		encrypted, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, plain := range []string{"new-token", "new-cookie", "new-csrf", "new-api-key"} {
			if bytes.Contains(encrypted, []byte(plain)) {
				t.Fatalf("%s contains cleartext", name)
			}
		}
	}
	reloaded, err := openAt(dir, old)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Auth != a || reloaded.Config != cfg {
		t.Fatal("protected configuration must take precedence")
	}
	if err := reloaded.SaveAuth(bili.Auth{}); err != nil {
		t.Fatal(err)
	}
	afterLogout, err := openAt(dir, old)
	if err != nil || afterLogout.Auth != (bili.Auth{}) {
		t.Fatalf("legacy login revived after logout: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(old, "auth.json")); err != nil || string(b) != authJSON {
		t.Fatal("legacy file was modified")
	}
	if pending, err := filepath.Glob(filepath.Join(dir, "pending-*")); err != nil || len(pending) != 0 {
		t.Fatal("leftover temporary state")
	}
}

func TestCorruptStateDoesNotFallBackToLegacy(t *testing.T) {
	dir, old := t.TempDir(), t.TempDir()
	writeFixture(t, old, "auth.json", `{"access_token":"legacy-secret"}`)
	writeFixture(t, dir, "auth.bin", "invalid-protected-secret")
	if _, err := openAt(dir, old); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("corrupt data must fail without secret disclosure")
	}
}

func TestSessionLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Lock(dir); err == nil {
		second()
		unlock()
		t.Fatal("duplicate session accepted")
	}
	unlock()
	release, err := Lock(dir)
	if err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	release()
}

func TestPreferences(t *testing.T) {
	dir, old := t.TempDir(), t.TempDir()
	e, err := openAt(dir, old)
	if err != nil {
		t.Fatal(err)
	}
	e.Categories = []string{"音乐"}
	if !reflect.DeepEqual(e.PreferredCategories(), []string{"鬼畜", "文史", "知识"}) {
		t.Fatal(e.PreferredCategories())
	}
	if err = e.SavePreferences([]string{"游戏"}); err != nil {
		t.Fatal(err)
	}
	next, err := openAt(dir, old)
	if err != nil || !reflect.DeepEqual(next.PreferredCategories(), []string{"游戏"}) {
		t.Fatal(err)
	}
}
