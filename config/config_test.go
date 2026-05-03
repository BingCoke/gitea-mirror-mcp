package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig_FromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := []byte(`{"gitea_url":"http://gitea.local","gitea_token":"tok123","github_token":"gh_tok"}`)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GiteaURL != "http://gitea.local" {
		t.Errorf("GiteaURL = %q, want %q", cfg.GiteaURL, "http://gitea.local")
	}
	if cfg.GiteaToken != "tok123" {
		t.Errorf("GiteaToken = %q, want %q", cfg.GiteaToken, "tok123")
	}
	if cfg.GitHubToken != "gh_tok" {
		t.Errorf("GitHubToken = %q, want %q", cfg.GitHubToken, "gh_tok")
	}
}

func TestLoadConfig_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	data := []byte(`{"gitea_url":"http://old","gitea_token":"old_tok"}`)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GITEA_URL", "http://new")
	t.Setenv("GITEA_TOKEN", "new_tok")

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GiteaURL != "http://new" {
		t.Errorf("GiteaURL = %q, want %q", cfg.GiteaURL, "http://new")
	}
	if cfg.GiteaToken != "new_tok" {
		t.Errorf("GiteaToken = %q, want %q", cfg.GiteaToken, "new_tok")
	}
}

func TestLoadConfig_MissingRequired(t *testing.T) {
	_, err := LoadConfig("")
	if err == nil {
		t.Fatal("expected error for missing config")
	}
}

func TestLoadConfig_EnvOnly(t *testing.T) {
	t.Setenv("GITEA_URL", "http://env-only")
	t.Setenv("GITEA_TOKEN", "env_tok")

	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GiteaURL != "http://env-only" {
		t.Errorf("GiteaURL = %q, want %q", cfg.GiteaURL, "http://env-only")
	}
}

func TestLoadConfig_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(path, []byte("not json"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
