package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	GiteaURL    string `json:"gitea_url"`
	GiteaToken  string `json:"gitea_token"`
	GitHubToken string `json:"github_token,omitempty"`
}

func LoadConfig(path string) (*Config, error) {
	cfg := &Config{}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config file: %w", err)
		}
	}

	if v := os.Getenv("GITEA_URL"); v != "" {
		cfg.GiteaURL = v
	}
	if v := os.Getenv("GITEA_TOKEN"); v != "" {
		cfg.GiteaToken = v
	}
	if v := os.Getenv("GITHUB_TOKEN"); v != "" {
		cfg.GitHubToken = v
	}

	if cfg.GiteaURL == "" {
		return nil, fmt.Errorf("gitea_url is required (set in config file or GITEA_URL env)")
	}
	if cfg.GiteaToken == "" {
		return nil, fmt.Errorf("gitea_token is required (set in config file or GITEA_TOKEN env)")
	}

	return cfg, nil
}
