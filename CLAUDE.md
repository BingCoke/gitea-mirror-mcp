# CLAUDE.md

This tow file provides a guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

An MCP (Model Context Protocol) server written in Go that mirrors Neovim plugins from GitHub to a self-hosted Gitea instance. Communicates over stdio transport using the `mark3labs/mcp-go` SDK.

## Build & Run

```bash
go build -o nvim-mirror-mcp.exe .
./nvim-mirror-mcp.exe -config config.json
```

Configuration via JSON file or environment variables: `GITEA_URL`, `GITEA_TOKEN`, `MIRROR_ORG`. Env vars override file values.

## Architecture

Single `package main`, flat file layout — no subpackages.

- **main.go** — Entry point. Wires config, Gitea client, and MCP server. Registers 6 tools then starts stdio transport via `server.ServeStdio()`.
- **config.go** — `Config` struct + `LoadConfig()`. JSON file → env var override → required-field validation.
- **gitea.go** — `GiteaClient` wrapping Gitea v1 REST API. `doRequest()` is the shared HTTP helper (adds auth header, reads body, checks status). Methods: `CreateMirror`, `GetRepo`, `ListRepos`, `DeleteRepo`. `RepoInfo.Empty` indicates a mirror is still cloning.
- **tools.go** — MCP tool definitions and handlers. Each tool is a pair: `XxxTool()` returns `mcp.Tool`, `HandleXxx()` returns the handler closure. Four tools: `mirror_plugin`, `list_mirrors`, `get_mirror_status`, `get_active_mirrors`.

## Data Flow

```
AI Assistant <--stdio--> MCPServer (main.go) <--HTTP--> Gitea API
```

## MCP SDK Pattern

Tools follow a consistent pattern — definition function returns `mcp.Tool` with parameter schemas, handler function returns a closure accepting `(context.Context, mcp.CallToolRequest)`:

```go
func MyTool() mcp.Tool {
    return mcp.NewTool("tool_name",
        mcp.WithDescription("..."),
        mcp.WithString("param", mcp.Required(), mcp.Description("...")),
    )
}

func HandleMyTool(deps...) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
    return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        args := getArgs(req)
        // ... handler logic
        return mcp.NewToolResultText("result"), nil
    }
}
```

## Notes

- Comments and user-facing strings are in Chinese (中文).
- `mirror_plugin` accepts an array of URLs, creates mirrors concurrently via goroutines, and verifies each repo exists with `mirror: true` before reporting success.
- `get_active_mirrors` queries Gitea for repos where `mirror: true && empty: true` (still cloning).
- `DeleteRepo` exists in `gitea.go` but is not exposed as an MCP tool.
- `extractRepoName()` in `tools.go` sanitizes GitHub URLs to valid Gitea repo names (alphanumeric, `-`, `_`, `.` only).
- `ListRepos` paginates at 50 per page until a short page is returned.
- No tests, no CI/CD, no linter config currently exist.
