package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gitea-mirror-mcp/gitea"
	"gitea-mirror-mcp/urlutil"

	"github.com/mark3labs/mcp-go/mcp"
)

// GetMirrorStatusTool returns the MCP tool definition for get_mirror_status.
func GetMirrorStatusTool() mcp.Tool {
	return mcp.NewTool("get_mirror_status",
		mcp.WithDescription("检查镜像状态，对比 GitHub 上游是否有新提交"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("镜像仓库名称，格式 owner/repo，如 nvim-lua/plenary.nvim"),
		),
	)
}

// HandleGetMirrorStatus returns the handler for the get_mirror_status tool.
func HandleGetMirrorStatus(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

		repo, err := client.GetRepo(ctx, parts[0], parts[1])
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

		ghOwner, ghRepo := urlutil.ExtractGitHubOwnerRepo(repo.OriginalURL)
		if ghOwner == "" {
			ghOwner, ghRepo = urlutil.ExtractGitHubOwnerRepo(repo.CloneURL)
		}
		if ghOwner == "" {
			sb.WriteString("状态: 无法从 clone URL 提取上游仓库信息\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		gc, _ := client.(*gitea.GiteaClient)
		giteaBase := gc.BaseURL() + "/api/v1"
		mirrorCommit, err := client.GetLatestCommit(ctx, giteaBase, gc.Token(), parts[0], parts[1])
		if err != nil {
			sb.WriteString(fmt.Sprintf("镜像最新 commit: 获取失败 (%v)\n", err))
			return mcp.NewToolResultText(sb.String()), nil
		}

		upstreamCommit, err := client.GetLatestCommit(ctx, "https://api.github.com", gc.GitHubToken, ghOwner, ghRepo)
		if err != nil {
			sb.WriteString(fmt.Sprintf("镜像 commit: %s (%s)\n", shortSHA(mirrorCommit.SHA), formatCommitDate(mirrorCommit.Commit.Committer.Date)))
			sb.WriteString(fmt.Sprintf("上游 commit: 获取失败 (%v)\n", err))
			sb.WriteString("提示: 配置 github_token 可提高 API 限额\n")
			return mcp.NewToolResultText(sb.String()), nil
		}

		sb.WriteString(fmt.Sprintf("镜像 commit: %s (%s)\n", shortSHA(mirrorCommit.SHA), formatCommitDate(mirrorCommit.Commit.Committer.Date)))
		sb.WriteString(fmt.Sprintf("上游 commit: %s (%s)\n", shortSHA(upstreamCommit.SHA), formatCommitDate(upstreamCommit.Commit.Committer.Date)))

		if mirrorCommit.SHA == upstreamCommit.SHA {
			sb.WriteString("状态: 已是最新\n")
		} else {
			cmp, err := client.CompareCommits(ctx, ghOwner, ghRepo, mirrorCommit.SHA, upstreamCommit.SHA)
			if err != nil {
				sb.WriteString("状态: 有新提交（无法获取详细对比）\n")
			} else {
				sb.WriteString(fmt.Sprintf("状态: 落后 %d 个 commit\n", cmp.AheadBy))
			}
		}

		return mcp.NewToolResultText(sb.String()), nil
	}
}

// formatCommitDate formats an ISO commit time into a readable format.
func formatCommitDate(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Format("2006-01-02 15:04")
}
