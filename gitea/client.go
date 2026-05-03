package gitea

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gitea-mirror-mcp/config"
)

// Client is the interface for interacting with Gitea and GitHub APIs.
type Client interface {
	EnsureOrg(ctx context.Context, name string) (string, error)
	CreateMirror(ctx context.Context, cloneURL, owner, name, description string) (*RepoInfo, error)
	GetRepo(ctx context.Context, owner, name string) (*RepoInfo, error)
	ListRepos(ctx context.Context) ([]RepoInfo, error)
	DeleteRepo(ctx context.Context, owner, name string) error
	SyncMirror(ctx context.Context, owner, name string) error
	GetLatestCommit(ctx context.Context, baseURL, token, owner, repo string) (*CommitInfo, error)
	CompareCommits(ctx context.Context, owner, repo, base, head string) (*CompareResult, error)
}

// GiteaClient implements Client using HTTP calls to Gitea and GitHub APIs.
type GiteaClient struct {
	baseURL     string
	token       string
	GitHubToken string
	HTTPClient  *http.Client
}

var _ Client = (*GiteaClient)(nil)

const maxBodySize = 10 << 20 // 10 MB

// NewGiteaClient creates a new GiteaClient from config.
func NewGiteaClient(cfg *config.Config) *GiteaClient {
	return &GiteaClient{
		baseURL:     strings.TrimRight(cfg.GiteaURL, "/"),
		token:       cfg.GiteaToken,
		GitHubToken: cfg.GitHubToken,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// BaseURL returns the Gitea base URL.
func (g *GiteaClient) BaseURL() string {
	return g.baseURL
}

// Token returns the Gitea API token.
func (g *GiteaClient) Token() string {
	return g.token
}

// doRequest makes an authenticated request to the Gitea API.
func (g *GiteaClient) doRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	reqURL := fmt.Sprintf("%s/api/v1%s", g.baseURL, path)
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "token "+g.token)
	req.Header.Set("Content-Type", "application/json")

	return g.executeRequest(req)
}

// doExternalRequest makes a request to an external API (e.g., GitHub) with a full URL and optional token.
func (g *GiteaClient) doExternalRequest(ctx context.Context, fullURL, token, method string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/json")

	return g.executeRequest(req)
}

// executeRequest executes an HTTP request and returns the response body.
func (g *GiteaClient) executeRequest(req *http.Request) ([]byte, error) {
	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(data))
	}

	return data, nil
}
