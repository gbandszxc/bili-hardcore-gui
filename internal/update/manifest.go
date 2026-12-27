package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

const (
	Repository     = "https://github.com/gbandszxc/bili-hardcore-gui"
	signingContext = Repository + "/update/v1\n"
	publicKey      = "Lyl9YTCm7ZlYRrmcZ8AWrawLcwmtbjzUmF2NixIvG/I="
)

var (
	version  = "v0.0.0"
	target   string
	stable   = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	suffixes = map[string]string{
		"windows-x64":     "-setup.exe",
		"windows-arm64":   "-setup.exe",
		"macos-arm64":     ".dmg",
		"macos-universal": ".dmg",
		"linux-x64":       ".AppImage",
	}
)

func Version() string { return version }

func Target() string {
	if target != "" {
		return target
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	if runtime.GOOS == "darwin" {
		if arch == "x64" {
			return "macos-universal"
		}
		return "macos-" + arch
	}
	return runtime.GOOS + "-" + arch
}

func newer(candidate, current string) bool {
	left, right := stable.FindStringSubmatch(candidate), stable.FindStringSubmatch(current)
	if left == nil || right == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		if len(left[i]) != len(right[i]) {
			return len(left[i]) > len(right[i])
		}
		if left[i] != right[i] {
			return left[i] > right[i]
		}
	}
	return false
}

func assetName(v, platform string) string {
	return "bili-hardcore-gui-" + v + "-" + platform + suffixes[platform]
}

type Asset struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version string           `json:"version"`
	Files   map[string]Asset `json:"files"`
}

type signedManifest struct {
	Manifest  json.RawMessage `json:"manifest"`
	Signature []byte          `json:"signature"`
}

func AssetNames(v string) ([]string, error) {
	if !stable.MatchString(v) {
		return nil, errors.New("版本必须是 vX.Y.Z")
	}
	var names []string
	for platform := range suffixes {
		names = append(names, assetName(v, platform))
	}
	return names, nil
}

func signingMessage(body []byte) []byte {
	return append([]byte(signingContext), body...)
}

func Sign(m Manifest, secret string) ([]byte, error) {
	return sign(m, secret, publicKey)
}

func sign(m Manifest, secret, expectedKey string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(secret))
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("请配置有效的 MYGO_UPDATE_PRIVATE_KEY")
	}
	body, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(signedManifest{body, ed25519.Sign(key, signingMessage(body))})
	if err != nil {
		return nil, err
	}
	if _, err := verify(data, expectedKey); err != nil {
		return nil, errors.New("更新密钥与内置公钥不匹配")
	}
	return data, nil
}

func verify(data []byte, key string) (Manifest, error) {
	var signed signedManifest
	var m Manifest
	pub, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(pub) != ed25519.PublicKeySize || json.Unmarshal(data, &signed) != nil ||
		!ed25519.Verify(pub, signingMessage(signed.Manifest), signed.Signature) {
		return m, errors.New("更新清单签名无效")
	}
	if json.Unmarshal(signed.Manifest, &m) != nil || !stable.MatchString(m.Version) {
		return m, errors.New("更新清单格式无效")
	}
	return m, nil
}

type Release struct {
	Version string
	Size    int64
	name    string
	digest  []byte
}

func (m Manifest) selectRelease(current, platform string) (*Release, error) {
	if !newer(m.Version, current) {
		return nil, nil
	}
	name := assetName(m.Version, platform)
	file, ok := m.Files[name]
	if !ok || suffixes[platform] == "" {
		return nil, fmt.Errorf("新版本缺少 %s 安装包", platform)
	}
	digest, err := hex.DecodeString(file.SHA256)
	if err != nil || len(digest) != sha256.Size || file.Size <= 0 || file.Size > 2<<30 {
		return nil, errors.New("更新包校验信息无效")
	}
	return &Release{m.Version, file.Size, name, digest}, nil
}
