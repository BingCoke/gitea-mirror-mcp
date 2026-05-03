package urlutil

import (
	"net/url"
	"strings"
)

// ExtractOwnerRepo extracts owner and repo name from a GitHub URL or owner/repo shorthand.
// Supports: https://github.com/user/repo, git@github.com:user/repo.git, github.com/user/repo, user/repo
func ExtractOwnerRepo(raw string) (string, string) {
	raw = strings.TrimSpace(raw)

	// SSH format: git@github.com:user/repo.git
	if strings.HasPrefix(raw, "git@") {
		return extractSSH(raw)
	}

	// Try URL parse (handles https:// and bare github.com/user/repo)
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		if !isGitHubHost(u.Host) {
			return "", ""
		}
		return extractFromPath(u.Path)
	}

	// owner/repo shorthand
	return extractShorthand(raw)
}

// ExtractGitHubOwnerRepo extracts owner/repo from a GitHub clone URL.
// Same as ExtractOwnerRepo but without host restriction (for existing mirror URLs).
func ExtractGitHubOwnerRepo(cloneURL string) (string, string) {
	cloneURL = strings.TrimSpace(cloneURL)

	if strings.HasPrefix(cloneURL, "git@") {
		return extractSSH(cloneURL)
	}

	u, err := url.Parse(cloneURL)
	if err != nil {
		return "", ""
	}
	return extractFromPath(u.Path)
}

// SanitizeName replaces non-alphanumeric characters (except -, _, .) with '-'.
func SanitizeName(name string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, name)
}

func extractSSH(raw string) (string, string) {
	idx := strings.Index(raw, ":")
	if idx < 0 {
		return "", ""
	}
	pathPart := raw[idx+1:]
	pathPart = strings.TrimSuffix(pathPart, ".git")
	parts := strings.SplitN(pathPart, "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return SanitizeName(parts[0]), SanitizeName(parts[1])
}

func extractFromPath(pathStr string) (string, string) {
	segments := []string{}
	for _, s := range strings.Split(strings.Trim(pathStr, "/"), "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	if len(segments) >= 2 {
		return SanitizeName(segments[0]), SanitizeName(strings.TrimSuffix(segments[1], ".git"))
	}
	return "", ""
}

func extractShorthand(raw string) (string, string) {
	raw = strings.TrimSuffix(raw, "/")
	raw = strings.TrimSuffix(raw, ".git")
	if idx := strings.LastIndex(raw, "/"); idx >= 0 {
		owner := raw[:idx]
		repo := raw[idx+1:]
		if idx2 := strings.LastIndex(owner, "/"); idx2 >= 0 {
			owner = owner[idx2+1:]
		}
		return SanitizeName(owner), SanitizeName(repo)
	}
	return "", ""
}

func isGitHubHost(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || host == "www.github.com"
}
