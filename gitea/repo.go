package gitea

import (
	"context"
	"encoding/json"
	"fmt"
)

// CreateMirror creates a mirror repository from a GitHub URL.
func (g *GiteaClient) CreateMirror(ctx context.Context, cloneURL, owner, name, description string) (*RepoInfo, error) {
	req := MigrationRequest{
		CloneAddr:   cloneURL,
		RepoName:    name,
		RepoOwner:   owner,
		Description: description,
		Private:     false,
		Mirror:      true,
		Service:     "github",
		AuthToken:   g.GitHubToken,
	}

	data, err := g.doRequest(ctx, "POST", "/repos/migrate", req)
	if err != nil {
		return nil, fmt.Errorf("create mirror: %w", err)
	}

	var repo RepoInfo
	if err := json.Unmarshal(data, &repo); err != nil {
		return nil, fmt.Errorf("unmarshal repo: %w", err)
	}

	return &repo, nil
}

// GetRepo retrieves repository information.
func (g *GiteaClient) GetRepo(ctx context.Context, owner, name string) (*RepoInfo, error) {
	path := fmt.Sprintf("/repos/%s/%s", owner, name)
	data, err := g.doRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var repo RepoInfo
	if err := json.Unmarshal(data, &repo); err != nil {
		return nil, fmt.Errorf("unmarshal repo: %w", err)
	}

	return &repo, nil
}

const maxPages = 100

// ListRepos lists all mirror repositories with pagination.
func (g *GiteaClient) ListRepos(ctx context.Context) ([]RepoInfo, error) {
	const pageSize = 50
	var allRepos []RepoInfo
	page := 1

	for page <= maxPages {
		path := fmt.Sprintf("/repos/search?mode=mirror&limit=%d&page=%d", pageSize, page)
		data, err := g.doRequest(ctx, "GET", path, nil)
		if err != nil {
			return nil, err
		}

		var resp SearchReposResponse
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("unmarshal repos: %w", err)
		}

		if !resp.Ok {
			return nil, fmt.Errorf("repos search returned ok=false")
		}

		allRepos = append(allRepos, resp.Data...)

		if len(resp.Data) == 0 || len(resp.Data) < pageSize {
			break
		}
		page++
	}

	return allRepos, nil
}

// DeleteRepo deletes a repository.
func (g *GiteaClient) DeleteRepo(ctx context.Context, owner, name string) error {
	path := fmt.Sprintf("/repos/%s/%s", owner, name)
	_, err := g.doRequest(ctx, "DELETE", path, nil)
	return err
}

// SyncMirror triggers a mirror sync for the given repository.
func (g *GiteaClient) SyncMirror(ctx context.Context, owner, name string) error {
	path := fmt.Sprintf("/repos/%s/%s/mirror-sync", owner, name)
	_, err := g.doRequest(ctx, "POST", path, nil)
	return err
}
