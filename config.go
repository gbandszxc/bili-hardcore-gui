package appconfig

import (
	_ "embed"
	"encoding/json"
)

//go:embed mygo.json
var config []byte

func Version() (string, error) {
	var app struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(config, &app); err != nil {
		return "", err
	}
	return app.Version, nil
}
