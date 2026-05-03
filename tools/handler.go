package tools

import (
	"gitea-mirror-mcp/gitea"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// MirrorClient is the interface that tool handlers depend on.
// It matches gitea.Client so handlers can be tested with mocks.
type MirrorClient = gitea.Client

// getArgs extracts the arguments map from an MCP tool request.
func getArgs(req mcp.CallToolRequest) map[string]any {
	if args, ok := req.Params.Arguments.(map[string]any); ok {
		return args
	}
	return nil
}

// shortSHA safely returns the first 8 characters of a SHA, or the full SHA if shorter.
func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// RegisterAll registers all MCP tools on the given server.
func RegisterAll(s interface {
	AddTool(tool mcp.Tool, handler server.ToolHandlerFunc)
}, client MirrorClient) {
	s.AddTool(MirrorPluginTool(), HandleMirrorPlugin(client))
	s.AddTool(ListMirrorsTool(), HandleListMirrors(client))
	s.AddTool(GetMirrorStatusTool(), HandleGetMirrorStatus(client))
	s.AddTool(GetActiveMirrorsTool(), HandleGetActiveMirrors(client))
	s.AddTool(SyncMirrorTool(), HandleSyncMirror(client))
	s.AddTool(DeleteRepoTool(), HandleDeleteRepo(client))
}
