package llm

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

// Keep advanced fields confined to the body. Error text deliberately never
// reflects user-provided JSON, which may contain pasted credentials.
func extraParams(c Config) (map[string]any, error) {
	raw := strings.TrimSpace(c.ExtraJSON)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 64<<10 {
		return nil, errors.New("高级参数不能超过 64 KiB")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var params map[string]any
	if !json.Valid([]byte(raw)) || dec.Decode(&params) != nil || params == nil {
		return nil, errors.New("高级参数必须是一个有效的 JSON 对象")
	}
	if !safeExtra(params, strings.TrimSpace(c.APIKey), 0) {
		return nil, errors.New("高级参数包含受保护字段、敏感信息或不安全的请求设置")
	}
	_, legacy := params["max_tokens"]
	_, modern := params["max_completion_tokens"]
	if legacy && modern {
		return nil, errors.New("高级参数中的两种输出上限只能选一种")
	}
	return params, nil
}

func safeExtra(value any, secret string, depth int) bool {
	if depth > 24 {
		return false
	}
	switch v := value.(type) {
	case string:
		return !containsCredential(v, secret)
	case []any:
		for _, item := range v {
			if !safeExtra(item, secret, depth+1) {
				return false
			}
		}
	case map[string]any:
		for key, item := range v {
			if strings.TrimSpace(key) == "" || strings.IndexFunc(key, unicode.IsControl) >= 0 || containsCredential(key, secret) {
				return false
			}
			name := strings.Map(func(r rune) rune {
				if unicode.IsLetter(r) || unicode.IsDigit(r) {
					return unicode.ToLower(r)
				}
				return -1
			}, key)
			switch name {
			case "model", "models", "messages", "prompt", "input", "instructions", "stream", "streamoptions",
				"tools", "toolchoice", "functioncall", "functions", "websearchoptions", "plugins", "mcpservers",
				"headers", "extraheaders", "httpheaders", "extrabody", "body", "extraquery", "query", "params",
				"url", "baseurl", "apibase", "endpoint", "proxy", "proxyurl", "webhook", "callback", "callbackurl",
				"auth", "authorization", "proxyauthorization", "cookie", "cookies", "key", "token", "bearer",
				"password", "credentials", "secret", "accesstoken", "refreshtoken", "clientsecret":
				return false
			}
			if strings.Contains(name, "apikey") || strings.HasSuffix(name, "authorization") || !safeExtra(item, secret, depth+1) {
				return false
			}
		}
	}
	return true
}

func containsCredential(value, key string) bool {
	// Local servers often use short placeholder keys; avoid matching these
	// against ordinary field names, e.g. a key of "a" in "temperature".
	return key != "" && (value == key || len(key) >= 8 && strings.Contains(value, key))
}

// WithThinking applies explicit replay settings. CLI and GUI overrides have priority over the saved model parameters.
// Drop only provider-specific thinking controls, preserving other fields.
func (cfg Config) WithThinking(thinking string) Config {
	if thinking == "" {
		return cfg
	}
	cfg.EnableThinking = thinking != "off"
	if cfg.EnableThinking {
		cfg.ReasoningEffort = thinking
	}
	if cfg.ExtraJSON != "" {
		var extra map[string]json.RawMessage
		if json.Unmarshal([]byte(cfg.ExtraJSON), &extra) == nil && extra != nil {
			for _, k := range []string{"thinking", "reasoning", "reasoning_effort", "enable_thinking"} {
				delete(extra, k)
			}
			b, _ := json.Marshal(extra)
			cfg.ExtraJSON = string(b)
		}
	}
	return cfg
}
