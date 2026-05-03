# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

An MCP (Model Context Protocol) server written in Go that mirrors Neovim plugins from GitHub to a self-hosted Gitea instance. Communicates over stdio transport using the `mark3labs/mcp-go` SDK.

## Build & Run

```bash
go build -o nvim-mirror-mcp.exe .
./nvim-mirror-mcp.exe -config config.json
```

Configuration via JSON file or environment variables: `GITEA_URL`, `GITEA_TOKEN`, `GITHUB_TOKEN`. Env vars override file values.

## Architecture

Multi-package layout with clear separation of concerns:

- **main.go** — Entry point. Loads config, creates Gitea client, registers MCP tools, starts stdio transport with signal handling.
- **config/** — `Config` struct + `LoadConfig()`. JSON file → env var override → required-field validation.
- **gitea/** — Gitea API client. `Client` interface + `GiteaClient` implementation.
  - `client.go` — Struct, constructors, `doRequest`/`doExternalRequest` HTTP helpers, `Client` interface.
  - `repo.go` — `CreateMirror`, `GetRepo`, `ListRepos`, `DeleteRepo`, `SyncMirror`.
  - `commit.go` — `GetLatestCommit`, `CompareCommits` for GitHub/Gitea commit comparison.
  - `org.go` — `EnsureOrg`, `getCurrentUser`.
  - `types.go` — Shared types: `RepoInfo`, `MigrationRequest`, `CommitInfo`, `CompareResult`.
- **tools/** — MCP tool definitions and handlers. Each tool is a separate file.
  - `handler.go` — `MirrorClient` interface alias, `getArgs` helper, `RegisterAll`.
  - `mirror.go` — `mirror_plugin` (batch mirror creation).
  - `list.go` — `list_mirrors` + `get_active_mirrors`.
  - `status.go` — `get_mirror_status` (compare with upstream).
  - `sync.go` — `sync_mirror` (batch sync trigger).
  - `delete.go` — `delete_repo` (with confirmation).
- **urlutil/** — URL parsing utilities: `ExtractOwnerRepo`, `ExtractGitHubOwnerRepo`, `SanitizeName`.

## Data Flow

```
AI Assistant <--stdio--> MCPServer (main.go)
                            ├── tools/  (handlers)
                            │     └── gitea.Client (interface)
                            └── gitea/  (HTTP to Gitea/GitHub APIs)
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

func HandleMyTool(client MirrorClient) func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
    return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        args := getArgs(req)
        // ... handler logic
        return mcp.NewToolResultText("result"), nil
    }
}
```

## Notes

- Comments and user-facing strings are in Chinese (中文).
- `mirror_plugin` accepts an array of URLs, creates mirrors concurrently via goroutines + channels, and verifies each repo exists with `mirror: true` before reporting success.
- `get_active_mirrors` queries Gitea for repos where `mirror: true && empty: true` (still cloning).
- `DeleteRepo` is exposed as the `delete_repo` MCP tool with a confirmation pattern.
- `ListRepos` paginates at 50 per page with a `maxPages = 100` safety limit.
- `tools/` depends only on the `gitea.Client` interface, enabling mock-based testing.
- `urlutil/` validates that URLs point to `github.com` before extracting owner/repo.
