package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Addr         string   `json:"addr"`
	SdcppBaseURL string   `json:"sdcpp_base_url"`
	SdcppAPIKey  string   `json:"sdcpp_api_key"`
	DataDir      string   `json:"data_dir"`
	SdcppCwd     string   `json:"sdcpp_cwd"`
	ModelDirs    []string `json:"model_dirs"`
}

func defaultConfig() Config {
	return Config{
		Addr:         ":8080",
		SdcppBaseURL: "http://127.0.0.1:8368",
		DataDir:      "data",
		SdcppCwd:     "../sd",
		ModelDirs:    []string{"../sd/models"},
	}
}

// loadConfig reads config.json (if present) then applies env overrides.
// Env names are documented in AGENTS.md.
func loadConfig() Config {
	cfg := defaultConfig()
	if b, err := os.ReadFile("config.json"); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if v := strings.TrimSpace(os.Getenv("SDUI_ADDR")); v != "" {
		cfg.Addr = v
	}
	if v := strings.TrimSpace(os.Getenv("SDCPP_BASE_URL")); v != "" {
		cfg.SdcppBaseURL = v
	}
	if v := os.Getenv("SDCPP_API_KEY"); v != "" {
		cfg.SdcppAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("SDUI_DATA_DIR")); v != "" {
		cfg.DataDir = v
	}
	if v := strings.TrimSpace(os.Getenv("SDCPP_CWD")); v != "" {
		cfg.SdcppCwd = v
	}
	if v := strings.TrimSpace(os.Getenv("SDUI_MODEL_DIRS")); v != "" {
		parts := filepath.SplitList(v)
		if len(parts) > 0 {
			cfg.ModelDirs = parts
		}
	}
	cfg.SdcppBaseURL = strings.TrimRight(cfg.SdcppBaseURL, "/")
	return cfg
}

func (c Config) outputsDir() string { return filepath.Join(c.DataDir, "outputs") }
func (c Config) thumbsDir() string  { return filepath.Join(c.DataDir, "thumbs") }
