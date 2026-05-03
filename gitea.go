package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type GiteaClient struct {
	baseURL     string
	token       string
	githubToken string
	httpClient  *http.Client
}

type RepoInfo struct {
	Name           string    `json:"name"`
	FullName       string    `json:"full_name"`
	Description    string    `json:"description"`
	CloneURL       string    `json:"clone_url"`
	OriginalURL    string    `json:"original_url"` // 镜像上游 URL（如 GitHub）
	HTMLURL        string    `json:"html_url"`
	UpdatedAt      time.Time `json:"updated_at"`
	Mirror         bool      `json:"mirror"`
	Empty          bool      `json:"empty"`
	MirrorInterval string    `json:"mirror_interval"` // 镜像同步间隔
	MirrorUpdated  string    `json:"mirror_updated"`  // 上次镜像同步时间
	Size           int       `json:"size"`            // 仓库大小 KB
}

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

func NewGiteaClient(cfg *Config) *GiteaClient {
	return &GiteaClient{
		baseURL:     strings.TrimRight(cfg.GiteaURL, "/"),
		token:       cfg.GiteaToken,
		githubToken: cfg.GitHubToken,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

const maxBodySize = 10 << 20 // 10 MB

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

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gitea API error (status %d): %s", resp.StatusCode, string(data))
	}

	return data, nil
}

// EnsureOrg 确保组织存在，不存在则自动创建。
// 如果 name 与已有 Gitea 用户同名，无法创建 org，
// 返回 (当前用户登录名, "owner-repoName") 作为回退。
func (g *GiteaClient) EnsureOrg(name string) (string, error) {
	ctx := context.Background()

	// 先检查是否已是组织
	_, err := g.doRequest(ctx, "GET", fmt.Sprintf("/orgs/%s", name), nil)
	if err == nil {
		return name, nil // 已是组织，直接用
	}

	// 尝试创建组织
	body := map[string]string{"username": name}
	_, err = g.doRequest(ctx, "POST", "/orgs", body)
	if err == nil {
		return name, nil
	}

	// 创建失败，检查是否因为同名用户已存在
	_, userErr := g.doRequest(ctx, "GET", fmt.Sprintf("/users/%s", name), nil)
	if userErr != nil {
		// 不是用户冲突，是其他错误
		return "", fmt.Errorf("创建组织 %s 失败: %w", name, err)
	}

	// 同名用户存在，回退到当前用户命名空间
	currentUser, err := g.getCurrentUser()
	if err != nil {
		return "", fmt.Errorf("获取当前用户失败: %w", err)
	}
	return currentUser, nil
}

// getCurrentUser 获取当前 token 对应的用户名
func (g *GiteaClient) getCurrentUser() (string, error) {
	data, err := g.doRequest(context.Background(), "GET", "/user", nil)
	if err != nil {
		return "", err
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(data, &user); err != nil {
		return "", fmt.Errorf("unmarshal user: %w", err)
	}
	return user.Login, nil
}

// CreateMirror 从 GitHub 创建镜像仓库
func (g *GiteaClient) CreateMirror(cloneURL, owner, name, description string) (*RepoInfo, error) {
	req := MigrationRequest{
		CloneAddr:   cloneURL,
		RepoName:    name,
		RepoOwner:   owner,
		Description: description,
		Private:     false,
		Mirror:      true,
		Service:     "github",
		AuthToken:   g.githubToken,
	}

	data, err := g.doRequest(context.Background(), "POST", "/repos/migrate", req)
	if err != nil {
		return nil, fmt.Errorf("create mirror: %w", err)
	}

	var repo RepoInfo
	if err := json.Unmarshal(data, &repo); err != nil {
		return nil, fmt.Errorf("unmarshal repo: %w", err)
	}

	return &repo, nil
}

// CreateMirrorWithContext 创建镜像仓库（支持 context 超时控制）
// 超时返回 nil, context.DeadlineExceeded，镜像在后台继续
func (g *GiteaClient) CreateMirrorWithContext(ctx context.Context, cloneURL, owner, name, description string) (*RepoInfo, error) {
	req := MigrationRequest{
		CloneAddr:   cloneURL,
		RepoName:    name,
		RepoOwner:   owner,
		Description: description,
		Private:     false,
		Mirror:      true,
		Service:     "github",
		AuthToken:   g.githubToken,
	}

	data, err := g.doRequest(ctx, "POST", "/repos/migrate", req)
	if err != nil {
		return nil, err
	}

	var repo RepoInfo
	if err := json.Unmarshal(data, &repo); err != nil {
		return nil, fmt.Errorf("unmarshal repo: %w", err)
	}

	return &repo, nil
}

// GetRepo 获取仓库信息
func (g *GiteaClient) GetRepo(owner, name string) (*RepoInfo, error) {
	path := fmt.Sprintf("/repos/%s/%s", owner, name)
	data, err := g.doRequest(context.Background(), "GET", path, nil)
	if err != nil {
		return nil, err
	}

	var repo RepoInfo
	if err := json.Unmarshal(data, &repo); err != nil {
		return nil, fmt.Errorf("unmarshal repo: %w", err)
	}

	return &repo, nil
}

// SearchReposResponse /repos/search 的响应结构
type SearchReposResponse struct {
	Ok   bool       `json:"ok"`
	Data []RepoInfo `json:"data"`
}

// ListRepos 列出所有镜像仓库（使用 /repos/search?mode=mirror）
func (g *GiteaClient) ListRepos(ctx context.Context) ([]RepoInfo, error) {
	const pageSize = 50
	var allRepos []RepoInfo
	page := 1

	for {
		path := fmt.Sprintf("/repos/search?mode=mirror&limit=%d&page=%d", pageSize, page)
		data, err := g.doRequest(ctx, "GET", path, nil)
		if err != nil {
			return nil, err
		}

		var resp SearchReposResponse
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, fmt.Errorf("unmarshal repos: %w", err)
		}

		allRepos = append(allRepos, resp.Data...)

		if len(resp.Data) == 0 || len(resp.Data) < pageSize {
			break
		}
		page++
	}

	return allRepos, nil
}

// DeleteRepo 删除仓库
func (g *GiteaClient) DeleteRepo(owner, name string) error {
	path := fmt.Sprintf("/repos/%s/%s", owner, name)
	_, err := g.doRequest(context.Background(), "DELETE", path, nil)
	return err
}

// SyncMirror 触发镜像仓库同步
func (g *GiteaClient) SyncMirror(owner, name string) error {
	path := fmt.Sprintf("/repos/%s/%s/mirror-sync", owner, name)
	_, err := g.doRequest(context.Background(), "POST", path, nil)
	return err
}

// CommitInfo 通用 commit 信息（GitHub / Gitea 共用）
type CommitInfo struct {
	SHA    string `json:"sha"`
	Commit struct {
		Committer struct {
			Date string `json:"date"`
		} `json:"committer"`
		Message string `json:"message"`
	} `json:"commit"`
}

// getLatestCommit 从指定 API 获取仓库最新 commit
func (g *GiteaClient) getLatestCommit(ctx context.Context, baseURL, token, owner, repo string) (*CommitInfo, error) {
	reqURL := fmt.Sprintf("%s/repos/%s/%s/commits?per_page=1", baseURL, owner, repo)
	req, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := g.httpClient.Do(req)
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

	var commits []CommitInfo
	if err := json.Unmarshal(data, &commits); err != nil {
		return nil, fmt.Errorf("unmarshal commits: %w", err)
	}
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commits found")
	}
	return &commits[0], nil
}

// CompareResult GitHub compare API 返回结果
type CompareResult struct {
	AheadBy  int `json:"ahead_by"`
	BehindBy int `json:"behind_by"`
}

// compareCommits 调用 GitHub compare API 比较两个 commit
func (g *GiteaClient) compareCommits(owner, repo, base, head string) (*CompareResult, error) {
	reqURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/compare/%s...%s", owner, repo, base, head)
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if g.githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+g.githubToken)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GitHub compare API error (status %d): %s", resp.StatusCode, string(data))
	}

	var result CompareResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("unmarshal compare result: %w", err)
	}
	return &result, nil
}
