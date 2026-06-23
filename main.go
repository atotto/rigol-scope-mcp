package main

import (
	"fmt"
	"log"
	"os"

	"github.com/atotto/rigol-scope-mcp/internal/scope"
	"github.com/atotto/rigol-scope-mcp/internal/server"
	"github.com/joho/godotenv"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

func main() {
	// Load .env if present (no error if absent).
	_ = godotenv.Load()

	ip := os.Getenv("RIGOL_IP")
	if ip == "" {
		fmt.Fprintln(os.Stderr, "RIGOL_IP environment variable is required")
		os.Exit(1)
	}

	cfg := server.Config{
		EnableSendRaw: os.Getenv("RIGOL_ENABLE_SEND_RAW") != "",
		ScreenshotDir: os.Getenv("RIGOL_SCREENSHOT_DIR"),
	}

	sc := scope.New(ip)
	s := server.New(sc, cfg)

	// Pin the stdio server to a single worker so tool calls are processed one at a
	// time in receive (FIFO) order. The scope speaks over a single-session TCP
	// connection and tolerates no concurrent SCPI I/O; the default 5-worker pool
	// would rely solely on Scope's mutex to serialise and could reorder requests.
	if err := mcpserver.ServeStdio(s, mcpserver.WithWorkerPoolSize(1)); err != nil {
		log.Fatalf("MCP server error: %v", err)
	}
}
