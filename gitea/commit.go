package gitea

import (
	"context"
	"encoding/json"
	"fmt"
)

// GetLatestCommit fetches the latest commit from the given API (Gitea or GitHub).
func (g *GiteaClient) GetLatestCommit(ctx context.Context, baseURL, token, owner, repo string) (*CommitInfo, error) {
	reqURL := fmt.Sprintf("%s/repos/%s/%s/commits?per_page=1", baseURL, owner, repo)
	data, err := g.doExternalRequest(ctx, reqURL, token, "GET")
	if err != nil {
		return nil, err
	}

	var commits []CommitInfo
	if err := json.Unmarshal(data, &commits); err != nil {
		return nil, fmt.Errorf("unmarshal commits: %w", err)
	}
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commits found")
	}
	return &commits[0], nil
}

// CompareCommits calls GitHub's compare API to compare two commits.
func (g *GiteaClient) CompareCommits(ctx context.Context, owner, repo, base, head string) (*CompareResult, error) {
	reqURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/compare/%s...%s", owner, repo, base, head)
	data, err := g.doExternalRequest(ctx, reqURL, g.GitHubToken, "GET")
	if err != nil {
		return nil, err
	}

	var result CompareResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("unmarshal compare result: %w", err)
	}
	return &result, nil
}
