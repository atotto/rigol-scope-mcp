// Package server wires up the MCP server and registers all Rigol scope tools.
package server

import (
	"github.com/atotto/rigol-scope-mcp/internal/scope"
	"github.com/mark3labs/mcp-go/server"
)

// Config holds server configuration.
type Config struct {
	EnableSendRaw  bool
	ScreenshotDir  string
}

// New creates and configures the MCP server with all scope tools registered.
func New(sc *scope.Scope, cfg Config) *server.MCPServer {
	s := server.NewMCPServer(
		"rigol-scope-mcp",
		"0.1.0",
		server.WithToolCapabilities(true),
	)
	registerTools(s, sc, cfg)
	return s
}
