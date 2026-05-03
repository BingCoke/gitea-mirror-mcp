package urlutil

import "testing"

func TestExtractOwnerRepo(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantOwner string
		wantRepo  string
	}{
		{"https URL", "https://github.com/nvim-lua/plenary.nvim", "nvim-lua", "plenary.nvim"},
		{"https with .git", "https://github.com/nvim-lua/plenary.nvim.git", "nvim-lua", "plenary.nvim"},
		{"SSH URL", "git@github.com:nvim-lua/plenary.nvim.git", "nvim-lua", "plenary.nvim"},
		{"bare github.com", "github.com/nvim-lua/plenary.nvim", "nvim-lua", "plenary.nvim"},
		{"owner/repo shorthand", "nvim-lua/plenary.nvim", "nvim-lua", "plenary.nvim"},
		{"trailing slash", "https://github.com/user/repo/", "user", "repo"},
		{"non-github host", "https://gitlab.com/user/repo", "", ""},
		{"empty string", "", "", ""},
		{"no slash", "just-a-name", "", ""},
		{"special chars", "https://github.com/user/my-plugin.lua", "user", "my-plugin.lua"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, repo := ExtractOwnerRepo(tt.input)
			if owner != tt.wantOwner || repo != tt.wantRepo {
				t.Errorf("ExtractOwnerRepo(%q) = (%q, %q), want (%q, %q)",
					tt.input, owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

func TestExtractGitHubOwnerRepo(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantOwner string
		wantRepo  string
	}{
		{"HTTPS", "https://github.com/user/repo.git", "user", "repo"},
		{"SSH", "git@github.com:user/repo.git", "user", "repo"},
		{"no .git suffix", "https://github.com/user/repo", "user", "repo"},
		{"non-github allowed", "https://gitea.local/user/repo", "user", "repo"},
		{"empty", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, repo := ExtractGitHubOwnerRepo(tt.input)
			if owner != tt.wantOwner || repo != tt.wantRepo {
				t.Errorf("ExtractGitHubOwnerRepo(%q) = (%q, %q), want (%q, %q)",
					tt.input, owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

func TestSanitizeName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"plenary.nvim", "plenary.nvim"},
		{"my-plugin", "my-plugin"},
		{"my_plugin", "my_plugin"},
		{"my plugin!", "my-plugin-"},
		{"UPPER", "UPPER"},
		{"123", "123"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := SanitizeName(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
