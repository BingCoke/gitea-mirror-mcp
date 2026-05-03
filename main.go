package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nvim-mirror-mcp/config"
	"nvim-mirror-mcp/gitea"
	"nvim-mirror-mcp/tools"

	"github.com/mark3labs/mcp-go/server"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "", "配置文件路径（包含 token、github_token）")
	showVersion := flag.Bool("version", false, "显示版本号")
	flag.Parse()

	if *showVersion {
		fmt.Println("nvim-mirror-mcp", version)
		os.Exit(0)
	}

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	client := gitea.NewGiteaClient(cfg)

	s := server.NewMCPServer(
		"nvim-mirror-mcp",
		"1.5.0",
		server.WithToolCapabilities(true),
	)

	tools.RegisterAll(s, client)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go func() {
		<-ctx.Done()
		fmt.Fprintln(os.Stderr, "收到退出信号，正在关闭...")
	}()

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}
