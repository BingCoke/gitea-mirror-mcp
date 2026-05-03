package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gitea-mirror-mcp/urlutil"

	"github.com/mark3labs/mcp-go/mcp"
)

// MirrorPluginTool returns the MCP tool definition for mirror_plugin.
func MirrorPluginTool() mcp.Tool {
	return mcp.NewTool("mirror_plugin",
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
}

type mirrorResult struct {
	URL    string
	Name   string
	Status string
	Detail string
}

// HandleMirrorPlugin returns the handler for the mirror_plugin tool.
func HandleMirrorPlugin(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := getArgs(req)
		if args == nil {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		rawURLs, ok := args["github_urls"].([]any)
		if !ok || len(rawURLs) == 0 {
			return mcp.NewToolResultError("github_urls is required and must be a non-empty array"), nil
		}

		description, _ := args["description"].(string)
		if len(rawURLs) > 1 && description != "" {
			description = ""
		}

		ch := make(chan mirrorResult, len(rawURLs))

		for _, raw := range rawURLs {
			rawURL, ok := raw.(string)
			if !ok || rawURL == "" {
				ch <- mirrorResult{Status: "失败", Detail: "URL 格式无效"}
				continue
			}

			owner, name := urlutil.ExtractOwnerRepo(rawURL)
			if name == "" {
				ch <- mirrorResult{URL: rawURL, Status: "失败", Detail: "无法提取仓库名"}
				continue
			}

			go func(githubURL, owner, repoName string) {
				if !strings.HasSuffix(githubURL, ".git") {
					githubURL += ".git"
				}

				targetOwner, err := client.EnsureOrg(ctx, owner)
				if err != nil {
					ch <- mirrorResult{URL: githubURL, Name: fmt.Sprintf("%s/%s", owner, repoName), Status: "失败", Detail: fmt.Sprintf("创建组织 org: %s 失败: %v", owner, err)}
					return
				}

				targetRepo := repoName
				if targetOwner != owner {
					targetRepo = owner + "-" + repoName
				}

				existing, err := client.GetRepo(ctx, targetOwner, targetRepo)
				if err == nil && existing != nil {
					ch <- mirrorResult{URL: githubURL, Name: fmt.Sprintf("%s/%s", targetOwner, targetRepo), Status: "已存在", Detail: fmt.Sprintf("URL: %s, 最后更新: %s", existing.HTMLURL, existing.UpdatedAt.Format("2006-01-02 15:04"))}
					return
				}

				timeoutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()

				repo, err := client.CreateMirror(timeoutCtx, githubURL, targetOwner, targetRepo, description)
				name := fmt.Sprintf("%s/%s", targetOwner, targetRepo)
				if err != nil && timeoutCtx.Err() == context.DeadlineExceeded {
					ch <- mirrorResult{URL: githubURL, Name: name, Status: "创建中", Detail: name + "（镜像中，稍后查询状态）"}
				} else if err != nil {
					ch <- mirrorResult{URL: githubURL, Name: name, Status: "失败", Detail: fmt.Sprintf("创建镜像失败: %v", err)}
				} else if repo != nil && repo.Empty {
					ch <- mirrorResult{URL: githubURL, Name: name, Status: "创建中", Detail: name + "（镜像中）"}
				} else {
					ch <- mirrorResult{URL: githubURL, Name: name, Status: "创建成功", Detail: name}
				}
			}(rawURL, owner, name)
		}

		results := make([]mirrorResult, 0, len(rawURLs))
		for range rawURLs {
			results = append(results, <-ch)
		}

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
