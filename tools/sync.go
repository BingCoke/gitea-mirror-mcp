package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// SyncMirrorTool returns the MCP tool definition for sync_mirror.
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

type syncResult struct {
	Name   string
	Status string
	Detail string
}

// HandleSyncMirror returns the handler for the sync_mirror tool.
func HandleSyncMirror(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		rawNames, ok := args["names"].([]any)
		if !ok || len(rawNames) == 0 {
			return mcp.NewToolResultError("names is required and must be a non-empty array"), nil
		}

		ch := make(chan syncResult, len(rawNames))

		for _, raw := range rawNames {
			name, ok := raw.(string)
			if !ok || name == "" {
				ch <- syncResult{Status: "失败", Detail: "名称格式无效"}
				continue
			}

			parts := strings.SplitN(name, "/", 2)
			if len(parts) != 2 {
				ch <- syncResult{Name: name, Status: "失败", Detail: "必须是 owner/repo 格式"}
				continue
			}

			go func(owner, repo, fullName string) {
				if err := client.SyncMirror(ctx, owner, repo); err != nil {
					ch <- syncResult{Name: fullName, Status: "失败", Detail: fmt.Sprintf("%v", err)}
				} else {
					ch <- syncResult{Name: fullName, Status: "已触发", Detail: "同步已在后台执行"}
				}
			}(parts[0], parts[1], name)
		}

		results := make([]syncResult, 0, len(rawNames))
		for range rawNames {
			results = append(results, <-ch)
		}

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
