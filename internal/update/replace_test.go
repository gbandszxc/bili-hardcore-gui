//go:build darwin || linux

package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchFailurePreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "installed")
	stage := filepath.Join(dir, "staged")
	for _, path := range []string{old, stage} {
		if err := os.WriteFile(path, []byte(path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(old)
	if err != nil {
		t.Fatal(err)
	}
	app := installation{dest: old, original: info}
	failed := errors.New("launch failed")
	err = app.exchangeAndLaunch(t.Context(), stage, func() error { return failed })
	if !errors.Is(err, failed) || app.keepWork || !sameFile(old, info) {
		t.Fatalf("failed to restore original: %v", err)
	}
	err = app.exchangeAndLaunch(t.Context(), stage, func() error {
		if err := os.Rename(old, old+".moved"); err != nil {
			t.Fatal(err)
		}
		return failed
	})
	if !errors.Is(err, failed) || !app.keepWork || !sameFile(stage, info) {
		t.Fatalf("lost backup after install path changed: %v", err)
	}
}
