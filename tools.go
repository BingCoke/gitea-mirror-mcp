package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func Print(){
	// func i need
	// ok
	// print hello wolrd
}

// getArgs 从请求中获取参数 map args
func getArgs(req mcp.CallToolRequest) map[string]any {
	if args, ok := req.Params.Arguments.(map[string]any); ok {
		return args
	}
	return nil
}

// MirrorPluginTool 镜像插件（支持批量拉去）
func MirrorPluginTool() mcp.Tool {
	tool := mcp.NewTool("mirror_plugin",
		mcp.WithDescription("镜像 Neovim 插件到 Gitea（支持批量拉取）"),
		mcp.WithArray("github_urls",
			mcp.Required(),
			mcp.Description("GitHub 仓库 URL 列表，如 [\"https://github.com/user/repo1\", \"https://github.com/user/repo2\"]"),
			mcp.Items(map[string]any{"type": "string"}),
			mcp.MinItems(1),
		),
		mcp.WithString("description",
			mcp.Description("仓库描述（仅对单个 URL 有效）"),
		),
	)
	return tool
}

func HandleMirrorPlugin(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		rawURLs, ok := args["github_urls"].([]any)
		if !ok || len(rawURLs) == 0 {
			return mcp.NewToolResultError("github_urls is required and must be a non-empty array"), nil
		}

		// 批量时忽略 description，避免所有仓库共享同一描述
		description, _ := args["description"].(string)
		if len(rawURLs) > 1 && description != "" {
			description = ""
		}

		type mirrorResult struct {
			URL    string
			Name   string
			Status string // "创建成功", "创建中", "已存在", "失败"
			Detail string
		}

		results := make([]mirrorResult, len(rawURLs))
		var wg sync.WaitGroup

		for i, raw := range rawURLs {
			rawURL, ok := raw.(string)
			if !ok || rawURL == "" {
				results[i] = mirrorResult{Status: "失败", Detail: "URL 格式无效a"}
				continue
			}

			owner, name := extractOwnerRepo(rawURL)
			if name == "" {
				results[i] = mirrorResult{URL: rawURL, Status: "失败", Detail: "无法提取仓库名"}
				continue
			}

			results[i] = mirrorResult{URL: rawURL, Name: fmt.Sprintf("%s/%s", owner, name)}
			wg.Add(1)

			go func(idx int, githubURL, owner, repoName string) {
				defer wg.Done()

				// 确保 URL 以 .git 结尾
				if !strings.HasSuffix(githubURL, ".git") {
					githubURL += ".git"
				}

				// 确保组织存在，同名用户时回退到当前用户命名空间,在用户的空间下使用
				targetOwner, err := gitea.EnsureOrg(owner)
				if err != nil {
					results[idx].Status = "失败"
					results[idx].Detail = fmt.Sprintf("创建组织 org: %s 失败: %v", owner, err)
					return
				}

				// 回退时在 repo 名前加 owner 前缀避免冲突
				targetRepo := repoName
				if targetOwner != owner {
					targetRepo = owner + "-" + repoName
				}

				// 检查是否已存在
				existing, err := gitea.GetRepo(targetOwner, targetRepo)
				if err == nil && existing != nil {
					results[idx].Status = "已存在"
					results[idx].Detail = fmt.Sprintf("URL: %s, 最后更新: %s",
						existing.HTMLURL, existing.UpdatedAt.Format("2006-01-02 15:04"))
					return
				}

				// 10 秒超时：返回快则直接拿结果，超时则后台继续
				timeoutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()

				repo, err := gitea.CreateMirrorWithContext(timeoutCtx, githubURL, targetOwner, targetRepo, description)
				if err != nil && errors.Is(err, context.DeadlineExceeded) {
					// 超时 = Gitea 后台仍在执行克隆
					results[idx].Status = "创建中"
					results[idx].Detail = fmt.Sprintf("%s/%s（镜像中，稍后查询状态）", targetOwner, targetRepo)
				} else if err != nil {
					results[idx].Status = "失败"
					results[idx].Detail = fmt.Sprintf("创建镜像失败: %v", err)
				} else if repo != nil && repo.Empty {
					// API 返回了但仓库还没克隆完
					results[idx].Status = "创建中"
					results[idx].Detail = fmt.Sprintf("%s/%s（镜像中）", targetOwner, targetRepo)
				} else {
					// 小仓库，直接克隆完成
					results[idx].Status = "创建成功"
					results[idx].Detail = fmt.Sprintf("%s/%s", targetOwner, targetRepo)
				}
			}(i, rawURL, owner, name)
		}

		wg.Wait()

		// 汇总结果
		var sb strings.Builder
		var created, cloning, existed, failed int
		for _, r := range results {
			sb.WriteString(fmt.Sprintf("[%s] %s — %s\n", r.Status, r.Name, r.Detail))
			switch r.Status {
			case "创建成功":
				created++
			case "创建中":
				cloning++
			case "已存在":
				existed++
			case "失败":
				failed++
			}
		}
		sb.WriteString(fmt.Sprintf("\n总计: %d 创建成功, %d 创建中, %d 已存在, %d 失败", created, cloning, existed, failed))

		return mcp.NewToolResultText(sb.String()), nil
	}
}

// ListMirrorsTool 列出所有镜像
func ListMirrorsTool() mcp.Tool {
	return mcp.NewTool("list_mirrors",
		mcp.WithDescription("列出所有已镜像的 Neovim 插件"),
		mcp.WithString("filter",
			mcp.Description("按名称过滤（支持模糊匹配）"),
		),
		mcp.WithBoolean("outdated_only",
			mcp.Description("仅显示有上游更新的镜像（需要配置 github_token）"),
		),
	)
}

type outdatedInfo struct {
	repo     RepoInfo
	behind   int
	checkErr string
}

func HandleListMirrors(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		var filter string
		var outdatedOnly bool
		if args != nil {
			filter, _ = args["filter"].(string)
			outdatedOnly, _ = args["outdated_only"].(bool)
		}

		repos, err := gitea.ListRepos(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("列出仓库失败: %v", err)), nil
		}

		var mirrors []RepoInfo
		for _, r := range repos {
			if r.Empty {
				continue // 跳过正在克隆的
			}
			if filter != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(filter)) {
				continue
			}
			mirrors = append(mirrors, r)
		}

		if len(mirrors) == 0 {
			return mcp.NewToolResultText("没有找到镜像仓库"), nil
		}

		// outdated_only 模式：并发检查所有镜像的上游状态
		if outdatedOnly {
			if gitea.githubToken == "" {
				return mcp.NewToolResultError("outdated_only 需要配置 github_token"), nil
			}

			infos := make([]outdatedInfo, len(mirrors))
			var wg sync.WaitGroup
			giteaBase := gitea.baseURL + "/api/v1"

			for i, r := range mirrors {
				infos[i].repo = r
				ghOwner, ghRepo := extractGitHubOwnerRepo(r.OriginalURL)
				if ghOwner == "" {
					ghOwner, ghRepo = extractGitHubOwnerRepo(r.CloneURL)
				}
				if ghOwner == "" {
					infos[i].checkErr = "无法提取上游仓库信息"
					continue
				}

				mOwner, _, _ := strings.Cut(r.FullName, "/")
				wg.Add(1)
				go func(idx int, gOwner, gRepo, mOwner, mRepo string) {
					defer wg.Done()

					mirrorCommit, err := gitea.getLatestCommit(ctx, giteaBase, gitea.token, mOwner, mRepo)
					if err != nil {
						infos[idx].checkErr = fmt.Sprintf("镜像 commit 获取失败: %v", err)
						return
					}

					upstreamCommit, err := gitea.getLatestCommit(ctx, "https://api.github.com", gitea.githubToken, gOwner, gRepo)
					if err != nil {
						infos[idx].checkErr = fmt.Sprintf("上游 commit 获取失败: %v", err)
						return
					}

					if mirrorCommit.SHA == upstreamCommit.SHA {
						infos[idx].behind = 0
						return
					}

					cmp, err := gitea.compareCommits(gOwner, gRepo, mirrorCommit.SHA, upstreamCommit.SHA)
					if err != nil {
						infos[idx].checkErr = "无法获取对比信息"
						return
					}
					infos[idx].behind = cmp.AheadBy
				}(i, ghOwner, ghRepo, mOwner, r.Name)
			}

			wg.Wait()

			// 过滤出有更新的
			var outdated []outdatedInfo
			for _, info := range infos {
				if info.checkErr != "" || info.behind > 0 {
					outdated = append(outdated, info)
				}
			}

			if len(outdated) == 0 {
				return mcp.NewToolResultText("所有镜像都已是最新"), nil
			}

			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("共 %d 个镜像需要更新:\n\n", len(outdated)))
			for _, info := range outdated {
				if info.checkErr != "" {
					sb.WriteString(fmt.Sprintf("- %s — 检查失败: %s\n", info.repo.Name, info.checkErr))
				} else {
					sb.WriteString(fmt.Sprintf("- %s — 落后 %d 个 commit\n  URL: %s\n  上次同步: %s\n",
						info.repo.Name, info.behind, info.repo.HTMLURL, info.repo.UpdatedAt.Format("2006-01-02 15:04")))
				}
			}

			return mcp.NewToolResultText(sb.String()), nil
		}

		// 普通列表模式
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("共 %d 个镜像:\n\n", len(mirrors)))
		for _, r := range mirrors {
			sb.WriteString(fmt.Sprintf("- %s\n  URL: %s\n  上游: %s\n  更新: %s\n  同步间隔: %s\n  大小: %d KB\n",
				r.Name, r.HTMLURL, r.OriginalURL, r.UpdatedAt.Format("2006-01-02 15:04"), r.MirrorInterval, r.Size))
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}

// GetMirrorStatusTool 检查镜像状态和上游更新
func GetMirrorStatusTool() mcp.Tool {
	return mcp.NewTool("get_mirror_status",
		mcp.WithDescription("检查镜像状态，对比 GitHub 上游是否有新提交"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("镜像仓库名称，格式 owner/repo，如 nvim-lua/plenary.nvim"),
		),
	)
}

func HandleGetMirrorStatus(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		name, _ := args["name"].(string)
		if name == "" {
			return mcp.NewToolResultError("name is required"), nil
		}

		parts := strings.SplitN(name, "/", 2)
		if len(parts) != 2 {
			return mcp.NewToolResultError("name 必须是 owner/repo 格式，如 nvim-lua/plenary.nvim"), nil
		}

		repo, err := gitea.GetRepo(parts[0], parts[1])
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("获取仓库信息失败: %v", err)), nil
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("仓库: %s\n", repo.FullName))
		sb.WriteString(fmt.Sprintf("URL: %s\n", repo.HTMLURL))
		sb.WriteString(fmt.Sprintf("是镜像: %v\n", repo.Mirror))

		if repo.Empty {
			sb.WriteString("状态: 镜像克隆中\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		if !repo.Mirror {
			sb.WriteString("状态: 非镜像仓库，无法检查上游更新\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		// 从 clone URL 提取 GitHub owner/repo
		ghOwner, ghRepo := extractGitHubOwnerRepo(repo.OriginalURL)
		if ghOwner == "" {
			ghOwner, ghRepo = extractGitHubOwnerRepo(repo.CloneURL)
		}
		if ghOwner == "" {
			sb.WriteString("状态: 无法从 clone URL 提取上游仓库信息\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		// 获取镜像最新 commit
		giteaBase := gitea.baseURL + "/api/v1"
		mirrorCommit, err := gitea.getLatestCommit(ctx, giteaBase, gitea.token, parts[0], parts[1])
		if err != nil {
			sb.WriteString(fmt.Sprintf("镜像最新 commit: 获取失败 (%v)\n", err))
			return mcp.NewToolResultText(sb.String()), nil
		}

		// 获取 GitHub 上游最新 commit
		upstreamCommit, err := gitea.getLatestCommit(ctx, "https://api.github.com", gitea.githubToken, ghOwner, ghRepo)
		if err != nil {
			sb.WriteString(fmt.Sprintf("镜像 commit: %s (%s)\n", mirrorCommit.SHA[:8], formatCommitDate(mirrorCommit.Commit.Committer.Date)))
			sb.WriteString(fmt.Sprintf("上游 commit: 获取失败 (%v)\n", err))
			sb.WriteString("提示: 配置 github_token 可提高 API 限额\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		sb.WriteString(fmt.Sprintf("镜像 commit: %s (%s)\n", mirrorCommit.SHA[:8], formatCommitDate(mirrorCommit.Commit.Committer.Date)))
		sb.WriteString(fmt.Sprintf("上游 commit: %s (%s)\n", upstreamCommit.SHA[:8], formatCommitDate(upstreamCommit.Commit.Committer.Date)))

		if mirrorCommit.SHA == upstreamCommit.SHA {
			sb.WriteString("状态: 已是最新 ✓\n")
		} else {
			// 调用 compare API 获取落后 commit 数
			cmp, err := gitea.compareCommits(ghOwner, ghRepo, mirrorCommit.SHA, upstreamCommit.SHA)
			if err != nil {
				sb.WriteString("状态: 有新提交（无法获取详细对比）\n")
			} else {
				sb.WriteString(fmt.Sprintf("状态: 落后 %d 个 commit\n", cmp.AheadBy))
			}
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}

// extractGitHubOwnerRepo 从 clone URL 提取 GitHub owner/repo
// 支持 https://github.com/user/repo.git 和 git@github.com:user/repo.git
func extractGitHubOwnerRepo(cloneURL string) (string, string) {
	// git@github.com:user/repo.git
	if strings.HasPrefix(cloneURL, "git@") {
		idx := strings.Index(cloneURL, ":")
		if idx >= 0 {
			pathPart := cloneURL[idx+1:]
			pathPart = strings.TrimSuffix(pathPart, ".git")
			parts := strings.SplitN(pathPart, "/", 2)
			if len(parts) == 2 {
				return parts[0], parts[1]
			}
		}
		return "", ""
	}

	// https://github.com/user/repo.git
	u, err := url.Parse(cloneURL)
	if err != nil {
		return "", ""
	}
	segments := []string{}
	for _, s := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	if len(segments) >= 2 {
		return segments[0], strings.TrimSuffix(segments[1], ".git")
	}
	return "", ""
}

// formatCommitDate 格式化 ISO commit 时间为可读格式
func formatCommitDate(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Format("2006-01-02 15:04")
}

// GetActiveMirrorsTool 查看正在进行中的镜像
func GetActiveMirrorsTool() mcp.Tool {
	return mcp.NewTool("get_active_mirrors",
		mcp.WithDescription("查看正在进行中（尚未完成克隆）的镜像仓库"),
	)
}

// SyncMirrorTool 触发镜像同步
func SyncMirrorTool() mcp.Tool {
	return mcp.NewTool("sync_mirror",
		mcp.WithDescription("触发镜像仓库从 GitHub 上游同步（支持批量）"),
		mcp.WithArray("names",
			mcp.Required(),
			mcp.Description("仓库名称列表，格式 owner/repo，如 [\"nvim-lua/plenary.nvim\"]"),
			mcp.Items(map[string]any{"type": "string"}),
			mcp.MinItems(1),
		),
	)
}

func HandleSyncMirror(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		rawNames, ok := args["names"].([]any)
		if !ok || len(rawNames) == 0 {
			return mcp.NewToolResultError("names is required and must be a non-empty array"), nil
		}

		type syncResult struct {
			Name   string
			Status string
			Detail string
		}

		results := make([]syncResult, len(rawNames))
		var wg sync.WaitGroup

		for i, raw := range rawNames {
			name, ok := raw.(string)
			if !ok || name == "" {
				results[i] = syncResult{Status: "失败", Detail: "名称格式无效"}
				continue
			}

			parts := strings.SplitN(name, "/", 2)
			if len(parts) != 2 {
				results[i] = syncResult{Name: name, Status: "失败", Detail: "必须是 owner/repo 格式"}
				continue
			}

			results[i] = syncResult{Name: name}
			wg.Add(1)

			go func(idx int, owner, repo string) {
				defer wg.Done()
				if err := gitea.SyncMirror(owner, repo); err != nil {
					results[idx].Status = "失败"
					results[idx].Detail = fmt.Sprintf("%v", err)
				} else {
					results[idx].Status = "已触发"
					results[idx].Detail = "同步已在后台执行"
				}
			}(i, parts[0], parts[1])
		}

		wg.Wait()

		var sb strings.Builder
		var synced, failed int
		for _, r := range results {
			sb.WriteString(fmt.Sprintf("[%s] %s — %s\n", r.Status, r.Name, r.Detail))
			if r.Status == "已触发" {
				synced++
			} else {
				failed++
			}
		}
		sb.WriteString(fmt.Sprintf("\n总计: %d 已触发, %d 失败", synced, failed))

		return mcp.NewToolResultText(sb.String()), nil
	}
}

func HandleGetActiveMirrors(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repos, err := gitea.ListRepos(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("列出仓库失败: %v", err)), nil
		}

		var active []RepoInfo
		for _, r := range repos {
			if r.Empty {
				active = append(active, r)
			}
		}

		if len(active) == 0 {
			return mcp.NewToolResultText("当前没有进行中的镜像"), nil
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("共 %d 个进行中的镜像:\n\n", len(active)))
		for _, r := range active {
			sb.WriteString(fmt.Sprintf("- %s\n  URL: %s\n",
				r.Name, r.HTMLURL))
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}

// DeleteRepoTool 删除镜像仓库
func DeleteRepoTool() mcp.Tool {
	return mcp.NewTool("delete_repo",
		mcp.WithDescription("删除 Gitea 上的镜像仓库（不可恢复）"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("仓库名称，格式 owner/repo，如 nvim-lua/plenary.nvim"),
		),
		mcp.WithBoolean("force",
			mcp.Description("是否跳过确认直接删除"),
		),
	)
}

func HandleDeleteRepo(gitea *GiteaClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		name, _ := args["name"].(string)
		if name == "" {
			return mcp.NewToolResultError("name is required"), nil
		}

		parts := strings.SplitN(name, "/", 2)
		if len(parts) != 2 {
			return mcp.NewToolResultError("name 必须是 owner/repo 格式"), nil
		}

		// 检查仓库是否存在
		repo, err := gitea.GetRepo(parts[0], parts[1])
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("仓库 %s 不存在: %v", name, err)), nil
		}

		// 非强制模式下返回仓库信息，提示确认
		force, _ := args["force"].(bool)
		if !force {
			return mcp.NewToolResultText(fmt.Sprintf(
				"确认删除以下仓库？\n  名称: %s\n  描述: %s\n  URL: %s\n  更新: %s\n\n添加 force=true 参数以确认删除。",
				repo.FullName, repo.Description, repo.HTMLURL,
				repo.UpdatedAt.Format("2006-01-02 15:04"),
			)), nil
		}

		if err := gitea.DeleteRepo(parts[0], parts[1]); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("删除失败: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("已删除仓库 %s", repo.FullName)), nil
	}
}

// sanitizeName 清理名称中的非法字符
func sanitizeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, name)
	return path.Base(name)
}

// extractOwnerRepo 从 GitHub URL 或 owner/repo 格式提取 owner 和仓库名
// 支持: https://github.com/user/repo, github.com/user/repo, user/repo
func extractOwnerRepo(raw string) (string, string) {
	raw = strings.TrimSpace(raw)

	// 尝试解析为 URL
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		// 取路径部分，去掉空段
		segments := []string{}
		for _, s := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if s != "" {
				segments = append(segments, s)
			}
		}
		if len(segments) >= 2 {
			repo := sanitizeName(strings.TrimSuffix(segments[1], ".git"))
			return sanitizeName(segments[0]), repo
		}
	}

	// owner/repo 格式
	raw = strings.TrimSuffix(raw, "/")
	raw = strings.TrimSuffix(raw, ".git")
	if idx := strings.LastIndex(raw, "/"); idx >= 0 {
		owner := raw[:idx]
		repo := raw[idx+1:]
		// 去掉可能残留的协议前缀
		if idx2 := strings.LastIndex(owner, "/"); idx2 >= 0 {
			owner = owner[idx2+1:]
		}
		return sanitizeName(owner), sanitizeName(repo)
	}

	return "", ""
}
