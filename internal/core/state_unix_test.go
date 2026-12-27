//go:build darwin || linux

package core

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"bili-hardcore-gui/internal/bili"
)

func TestConcurrentFirstSavesShareKey(t *testing.T) {
	dir, legacy := t.TempDir(), t.TempDir()
	auth := bili.Auth{MID: "7", AccessToken: "example"}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			e := &Engine{Dir: dir}
			if err := e.SaveAuth(auth); err != nil {
				t.Error(err)
				return
			}
			reloaded, err := openAt(dir, legacy)
			if err != nil || reloaded.Auth != auth {
				t.Errorf("concurrent save cannot be reopened: %v", err)
			}
		})
	}
	wg.Wait()
	key := filepath.Join(dir, "state.key")
	info, err := os.Stat(key)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("expected user-only key: %v", err)
	}
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := openAt(dir, legacy); err == nil {
		t.Fatal("missing key silently discarded protected state")
	}
}
