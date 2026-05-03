package gitea

import "time"

// RepoInfo represents a Gitea repository.
type RepoInfo struct {
	Name           string    `json:"name"`
	FullName       string    `json:"full_name"`
	Description    string    `json:"description"`
	CloneURL       string    `json:"clone_url"`
	OriginalURL    string    `json:"original_url"`
	HTMLURL        string    `json:"html_url"`
	UpdatedAt      time.Time `json:"updated_at"`
	Mirror         bool      `json:"mirror"`
	Empty          bool      `json:"empty"`
	MirrorInterval string    `json:"mirror_interval"`
	MirrorUpdated  string    `json:"mirror_updated"`
	Size           int       `json:"size"`
}

// MigrationRequest is the payload for Gitea's /repos/migrate endpoint.
type MigrationRequest struct {
	CloneAddr      string `json:"clone_addr"`
	RepoName       string `json:"repo_name"`
	RepoOwner      string `json:"repo_owner"`
	Description    string `json:"description,omitempty"`
	Private        bool   `json:"private"`
	Mirror         bool   `json:"mirror"`
	Service        string `json:"service,omitempty"`
	MirrorInterval string `json:"mirror_interval,omitempty"`
	AuthToken      string `json:"auth_token,omitempty"`
}

// SearchReposResponse is the response from /repos/search.
type SearchReposResponse struct {
	Ok   bool       `json:"ok"`
	Data []RepoInfo `json:"data"`
}

// CommitInfo represents a commit from GitHub or Gitea API.
type CommitInfo struct {
	SHA    string `json:"sha"`
	Commit struct {
		Committer struct {
			Date string `json:"date"`
		} `json:"committer"`
		Message string `json:"message"`
	} `json:"commit"`
}

// CompareResult is the result from GitHub's compare API.
type CompareResult struct {
	AheadBy  int `json:"ahead_by"`
	BehindBy int `json:"behind_by"`
}
