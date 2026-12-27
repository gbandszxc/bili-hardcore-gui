// Package core coordinates the native UI and command-line quiz sessions.
package core

import (
	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/llm"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

type Engine struct {
	Dir        string
	B          *bili.Client
	Config     llm.Config
	Auth       bili.Auth
	Categories []string
	History    []Entry
}

func Open() (*Engine, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return openAt(filepath.Join(root, "BiliHardcoreGUI"), filepath.Join(home, ".bili-hardcore"))
}

func openAt(dir, legacy string) (*Engine, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	e := &Engine{Dir: dir, Config: llm.Config{BaseURL: "https://api.deepseek.com/v1/chat/completions", Model: "deepseek-flash", ReasoningEffort: "high"}}
	var history storedHistory
	for name, dst := range map[string]any{"auth": &e.Auth, "openai_config": &e.Config, "categories": &e.Categories, "history": &history} {
		b, err := os.ReadFile(filepath.Join(dir, name+".bin"))
		if errors.Is(err, os.ErrNotExist) && name != "history" {
			b, err = os.ReadFile(filepath.Join(legacy, name+".json"))
		} else if err == nil {
			b, err = protect(b, false)
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败：%w", name, err)
		}
		if json.Unmarshal(b, dst) != nil {
			return nil, fmt.Errorf("%s 配置格式异常", name)
		}
	}
	if history.MID == e.Auth.MID {
		e.History = history.Entries
	}
	e.B = bili.New(e.Auth)
	return e, nil
}

// Windows DPAPI binds persisted data to the current Windows user.
func protect(b []byte, encrypt bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("本地文件为空")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func (e *Engine) save(name string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	b, err = protect(b, true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(e.Dir, "pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(e.Dir, name+".bin"))
}

func (e *Engine) SaveAuth(a bili.Auth) error {
	if err := e.save("auth", a); err != nil {
		return err
	}
	if e.Auth.MID != a.MID {
		e.History = nil
	}
	e.Auth = a
	e.B = bili.New(a)
	return nil
}

func (e *Engine) SaveConfig(c llm.Config) error {
	if err := llm.Validate(c); err != nil {
		return err
	}
	if err := e.save("openai_config", c); err != nil {
		return err
	}
	e.Config = c
	return nil
}

// Lock holds an exclusive Windows file handle. Process exit also releases it.
func Lock(dir string) (func(), error) {
	return lockFile(dir, "session.lock")
}

func lockFile(dir, name string) (func(), error) {
	path, err := windows.UTF16PtrFromString(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, errors.New("已有答题任务正在运行，请先暂停该任务")
	}
	if err != nil {
		return nil, err
	}
	return func() { windows.CloseHandle(handle) }, nil
}

type storedHistory struct {
	MID     string
	Entries []Entry
}

func (e *Engine) saveHistory() error { return e.save("history", storedHistory{e.Auth.MID, e.History}) }

type challenge struct{ MID, Token string }

func (e *Engine) SaveChallenge(token string) error {
	return e.save("cli_challenge", challenge{e.Auth.MID, token})
}

func (e *Engine) TakeChallenge() (string, error) {
	path := filepath.Join(e.Dir, "cli_challenge.bin")
	b, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("请先运行 prepare 获取验证图片")
	}
	if err = os.Remove(path); err != nil {
		return "", err
	}
	b, err = protect(b, false)
	if err != nil {
		return "", err
	}
	var ch challenge
	if json.Unmarshal(b, &ch) != nil || ch.MID != e.Auth.MID || ch.Token == "" {
		return "", errors.New("验证信息失效，请重新运行 prepare")
	}
	return ch.Token, nil
}

// Preferred categories are independent of the previous trial's prompt context.
type preferences struct {
	MID   string
	Names []string
}

func (e *Engine) PreferredCategories() []string {
	defaults := []string{"鬼畜", "文史", "知识"}
	b, err := os.ReadFile(filepath.Join(e.Dir, "preference.bin"))
	if err != nil {
		return defaults
	}
	b, err = protect(b, false)
	if err != nil {
		return defaults
	}
	var prefs preferences
	if json.Unmarshal(b, &prefs) != nil || prefs.MID != e.Auth.MID || len(prefs.Names) > 3 {
		return defaults
	}
	return prefs.Names
}

func (e *Engine) SavePreferences(names []string) error {
	return e.save("preference", preferences{MID: e.Auth.MID, Names: names})
}
