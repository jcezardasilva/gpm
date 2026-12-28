// gpm-mcp exposes GPM to AI assistants as an MCP server. It uses stdio unless
// -http is given. It works with or without the tray app running: both share
// %APPDATA%\GPM\profiles.json.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gpm/internal/mcpserver"
	"gpm/internal/profiles"
)

var version = "dev" // set with -ldflags "-X main.version=..."

func main() {
	addr := flag.String("http", "", `serve streamable HTTP on this address (e.g. "127.0.0.1:8765") instead of stdio`)
	flag.Parse()
	// Logs go to stderr: on stdio, stdout belongs to the protocol.
	if err := run(*addr, os.Getenv("GPM_MCP_TOKEN")); err != nil {
		log.Fatal(err)
	}
}

func run(addr, token string) error {
	if addr != "" {
		if err := mcpserver.CheckExposure(addr, token); err != nil {
			return err
		}
	}
	path, err := profiles.DefaultPath()
	if err != nil {
		return err
	}
	store, err := profiles.Open(path)
	if err != nil {
		return err
	}
	srv, err := mcpserver.New(store, version)
	if err != nil {
		return err
	}
	defer srv.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if addr != "" {
		return serveHTTP(ctx, srv, addr, token)
	}
	if err := srv.MCP().Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func serveHTTP(ctx context.Context, srv *mcpserver.Server, addr, token string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.HTTPHandler(token), ReadHeaderTimeout: 10 * time.Second}
	slog.Info("MCP server ready", "url", "http://"+ln.Addr().String()+mcpserver.Path, "token", token != "")

	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Clients keep event streams open, so don't wait for them for long.
	stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := hs.Shutdown(stop); errors.Is(err, context.DeadlineExceeded) {
		return hs.Close()
	} else {
		return err
	}
}
