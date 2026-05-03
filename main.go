package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/server"
)

func main() {
	configPath := flag.String("config", "", "配置文件路径 包括token, githubToken")

	// parser config
	flag.Parse()


	// 加载配置
	cfg, err := LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	// 创建 Gitea 客户端
	gitea := NewGiteaClient(cfg)

	// 创建 MCP Server
	s := server.NewMCPServer(
		"nvim-mirror-mcp",
		"1.0.0-dev",
		server.WithToolCapabilities(true),
	)

	// 注册 Tools
	s.AddTool(MirrorPluginTool(), HandleMirrorPlugin(gitea))
	s.AddTool(ListMirrorsTool(), HandleListMirrors(gitea))
	s.AddTool(GetMirrorStatusTool(), HandleGetMirrorStatus(gitea))
	s.AddTool(GetActiveMirrorsTool(), HandleGetActiveMirrors(gitea))
	s.AddTool(SyncMirrorTool(), HandleSyncMirror(gitea))
	s.AddTool(DeleteRepoTool(), HandleDeleteRepo(gitea))

	// 启动 stdio transport
	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}
