package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	// GiteaURL 是你的 Gitea 实例地址，如 http://localhost:3000
	GiteaURL string `json:"gitea_url"`
	// GiteaToken 是 Gitea 的 API Token，在 Gitea 设置 -> 应用 -> 生成令牌
	GiteaToken string `json:"gitea_token"`
	// GitHubToken 用于访问 GitHub API，提高限额（可选）
	GitHubToken string `json:"github_token,omitempty"`
}

func LoadConfig(path string) (*Config, error) {
	cfg := &Config{}

	// 1. 从文件读取
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config file: %w", err)
		}
	}

	// 2. 环境变量覆盖
	if v := os.Getenv("GITEA_URL"); v != "" {
		cfg.GiteaURL = v
	}
	if v := os.Getenv("GITEA_TOKEN"); v != "" {
		cfg.GiteaToken = v
	}
	if v := os.Getenv("GITHUB_TOKEN"); v != "" {
		cfg.GitHubToken = v
	}

	// 3. 校验必填项
	if cfg.GiteaURL == "" {
		return nil, fmt.Errorf("gitea_url is required (set in config file or GITEA_URL env)")
	}
	if cfg.GiteaToken == "" {
		return nil, fmt.Errorf("gitea_token is required (set in config file or GITEA_TOKEN env)")
	}

	return cfg, nil
}
