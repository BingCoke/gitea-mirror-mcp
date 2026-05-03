package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// DeleteRepoTool returns the MCP tool definition for delete_repo.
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

// HandleDeleteRepo returns the handler for the delete_repo tool.
func HandleDeleteRepo(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

		repo, err := client.GetRepo(ctx, parts[0], parts[1])
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("仓库 %s 不存在: %v", name, err)), nil
		}

		force, _ := args["force"].(bool)
		if !force {
			return mcp.NewToolResultText(fmt.Sprintf(
				"确认删除以下仓库？\n  名称: %s\n  描述: %s\n  URL: %s\n  更新: %s\n\n添加 force=true 参数以确认删除。",
				repo.FullName, repo.Description, repo.HTMLURL,
				repo.UpdatedAt.Format("2006-01-02 15:04"),
			)), nil
		}

		if err := client.DeleteRepo(ctx, parts[0], parts[1]); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("删除失败: %v", err)), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("已删除仓库 %s", repo.FullName)), nil
	}
}
