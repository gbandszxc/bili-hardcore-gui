package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"bili-hardcore-gui/internal/bili"
	"bili-hardcore-gui/internal/llm"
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
		if errors.Is(err, os.ErrNotExist) {
			if name == "history" {
				continue
			}
			b, err = os.ReadFile(filepath.Join(legacy, name+".json"))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
		} else if err == nil {
			b, err = e.protect(name, b, false)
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

func (e *Engine) save(name string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	b, err = e.protect(name, b, true)
	if err != nil {
		return err
	}
	return writeStateFile(filepath.Join(e.Dir, name+".bin"), b, replaceFile)
}

func writeStateFile(dst string, b []byte, publish func(src, dst string) error) error {
	f, err := os.CreateTemp(filepath.Dir(dst), "pending-*")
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
	return publish(f.Name(), dst)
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

var errSessionLocked = errors.New("已有答题任务正在运行，请先暂停该任务")

func Lock(dir string) (func(), error) {
	return lockFile(dir, "session.lock")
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
	b, err = e.protect("cli_challenge", b, false)
	if err != nil {
		return "", err
	}
	var ch challenge
	if json.Unmarshal(b, &ch) != nil || ch.MID != e.Auth.MID || ch.Token == "" {
		return "", errors.New("验证信息失效，请重新运行 prepare")
	}
	return ch.Token, nil
}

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
	b, err = e.protect("preference", b, false)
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
