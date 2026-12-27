package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestSignedWebUpdate(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	trusted := base64.StdEncoding.EncodeToString(pub)
	payload := []byte("test package")
	digest := sha256.Sum256(payload)
	asset := Asset{int64(len(payload)), hex.EncodeToString(digest[:])}
	name := assetName("v1.10.0", Target())
	m := Manifest{"v1.10.0", map[string]Asset{name: asset}}
	data, err := sign(m, base64.StdEncoding.EncodeToString(key), trusted)
	if err != nil {
		t.Fatal(err)
	}

	original := client.Transport
	t.Cleanup(func() { client.Transport = original })
	download := payload
	client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		var content []byte
		switch req.URL.String() {
		case Repository + "/releases/latest/download/update.json":
			content = data
		case Repository + "/releases/download/v1.10.0/" + name:
			content = download
		default:
			t.Fatalf("unexpected request %v", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(content)), ContentLength: -1}, nil
	})
	r, err := check(t.Context(), "v1.9.0", trusted)
	if err != nil || r == nil || r.Size != asset.Size {
		t.Fatalf("signed update: %v, %v", r, err)
	}
	file := filepath.Join(t.TempDir(), "download")
	var received int64
	if err := r.download(t.Context(), file, func(n int64, _ float64) { received = n }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, payload) || received != asset.Size {
		t.Fatal("verified download or final progress does not match")
	}

	for _, download = range [][]byte{[]byte("fake package"), payload[:5], append(payload, 0)} {
		if err := r.download(t.Context(), filepath.Join(t.TempDir(), "download"), nil); err == nil {
			t.Fatal("accepted damaged download")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.download(ctx, filepath.Join(t.TempDir(), "download"), nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled download: %v", err)
	}
	data = bytes.ReplaceAll(data, []byte("v1.10.0"), []byte("v1.11.0"))
	if _, err := check(t.Context(), "v1.9.0", trusted); err == nil {
		t.Fatal("accepted modified manifest")
	}
}

func TestUpdateChannel(t *testing.T) {
	m := Manifest{"v1.10.0", map[string]Asset{
		"bili-hardcore-gui-v1.10.0-macos-universal.dmg": {42, hex.EncodeToString(make([]byte, 32))},
	}}
	if r, err := m.selectRelease("v1.9.9", "macos-universal"); err != nil || r == nil {
		t.Fatal("universal update not found", err)
	}
	if r, err := m.selectRelease("v1.9.9", "macos-arm64"); err == nil || r != nil {
		t.Fatal("ARM64 switched to Universal")
	}
	for _, v := range []string{"v1.10.0", "v1.10.1", "v2.0.0"} {
		if r, err := m.selectRelease(v, "macos-universal"); err != nil || r != nil {
			t.Fatalf("offered same version or downgrade from %s", v)
		}
	}
}
