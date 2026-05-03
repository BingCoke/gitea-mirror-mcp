package tools

import (
	"context"
	"fmt"
	"strings"

	"gitea-mirror-mcp/gitea"
	"gitea-mirror-mcp/urlutil"

	"github.com/mark3labs/mcp-go/mcp"
)

// ListMirrorsTool returns the MCP tool definition for list_mirrors.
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
	repo          gitea.RepoInfo
	commitsBehind int
	checkErr      string
}

// HandleListMirrors returns the handler for the list_mirrors tool.
func HandleListMirrors(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		var filter string
		var outdatedOnly bool
		if args != nil {
			filter, _ = args["filter"].(string)
			outdatedOnly, _ = args["outdated_only"].(bool)
		}

		repos, err := client.ListRepos(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("列出仓库失败: %v", err)), nil
		}

		var mirrors []gitea.RepoInfo
		for _, r := range repos {
			if r.Empty {
				continue
			}
			if filter != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(filter)) {
				continue
			}
			mirrors = append(mirrors, r)
		}

		if len(mirrors) == 0 {
			return mcp.NewToolResultText("没有找到镜像仓库"), nil
		}

		if outdatedOnly {
			return handleOutdatedList(ctx, client, mirrors)
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("共 %d 个镜像:\n\n", len(mirrors)))
		for _, r := range mirrors {
			sb.WriteString(fmt.Sprintf("- %s\n  URL: %s\n  上游: %s\n  更新: %s\n  同步间隔: %s\n  大小: %d KB\n",
				r.Name, r.HTMLURL, r.OriginalURL, r.UpdatedAt.Format("2006-01-02 15:04"), r.MirrorInterval, r.Size))
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}

func handleOutdatedList(ctx context.Context, client MirrorClient, mirrors []gitea.RepoInfo) (*mcp.CallToolResult, error) {
	gc, ok := client.(*gitea.GiteaClient)
	if !ok || gc.GitHubToken == "" {
		return mcp.NewToolResultError("outdated_only 需要配置 github_token"), nil
	}

	giteaBase := gc.BaseURL() + "/api/v1"
	ch := make(chan outdatedInfo, len(mirrors))

	for _, r := range mirrors {
		ghOwner, ghRepo := urlutil.ExtractGitHubOwnerRepo(r.OriginalURL)
		if ghOwner == "" {
			ghOwner, ghRepo = urlutil.ExtractGitHubOwnerRepo(r.CloneURL)
		}
		if ghOwner == "" {
			ch <- outdatedInfo{repo: r, checkErr: "无法提取上游仓库信息"}
			continue
		}

		mOwner, _, _ := strings.Cut(r.FullName, "/")
		go func(gOwner, gRepo, mOwner, mRepo string, repo gitea.RepoInfo) {
			mirrorCommit, err := client.GetLatestCommit(ctx, giteaBase, gc.Token(), mOwner, mRepo)
			if err != nil {
				ch <- outdatedInfo{repo: repo, checkErr: fmt.Sprintf("镜像 commit 获取失败: %v", err)}
				return
			}

			upstreamCommit, err := client.GetLatestCommit(ctx, "https://api.github.com", gc.GitHubToken, gOwner, gRepo)
			if err != nil {
				ch <- outdatedInfo{repo: repo, checkErr: fmt.Sprintf("上游 commit 获取失败: %v", err)}
				return
			}

			if mirrorCommit.SHA == upstreamCommit.SHA {
				ch <- outdatedInfo{repo: repo, commitsBehind: 0}
				return
			}

			cmp, err := client.CompareCommits(ctx, gOwner, gRepo, mirrorCommit.SHA, upstreamCommit.SHA)
			if err != nil {
				ch <- outdatedInfo{repo: repo, checkErr: "无法获取对比信息"}
				return
			}
			// GitHub compare API: ahead_by = how far head (upstream) is ahead of base (mirror)
			// This equals how far behind the mirror is.
			ch <- outdatedInfo{repo: repo, commitsBehind: cmp.AheadBy}
		}(ghOwner, ghRepo, mOwner, r.Name, r)
	}

	infos := make([]outdatedInfo, 0, len(mirrors))
	for range mirrors {
		infos = append(infos, <-ch)
	}

	var outdated []outdatedInfo
	for _, info := range infos {
		if info.checkErr != "" || info.commitsBehind > 0 {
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
				info.repo.Name, info.commitsBehind, info.repo.HTMLURL, info.repo.UpdatedAt.Format("2006-01-02 15:04")))
		}
	}

	return mcp.NewToolResultText(sb.String()), nil
}

// GetActiveMirrorsTool returns the MCP tool definition for get_active_mirrors.
func GetActiveMirrorsTool() mcp.Tool {
	return mcp.NewTool("get_active_mirrors",
		mcp.WithDescription("查看正在进行中（尚未完成克隆）的镜像仓库"),
	)
}

// HandleGetActiveMirrors returns the handler for the get_active_mirrors tool.
func HandleGetActiveMirrors(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repos, err := client.ListRepos(ctx)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("列出仓库失败: %v", err)), nil
		}

		var active []gitea.RepoInfo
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
			sb.WriteString(fmt.Sprintf("- %s\n  URL: %s\n", r.Name, r.HTMLURL))
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}
