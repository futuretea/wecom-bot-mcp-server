// Package http serves the MCP HTTP and SSE endpoints.
package http

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/config"
	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/logging"
	"github.com/futuretea/wecom-bot-mcp-server/pkg/server/mcp"
)

const (
	healthEndpoint     = "/healthz"
	mcpEndpoint        = "/mcp"
	sseEndpoint        = "/sse"
	sseMessageEndpoint = "/message"
)

// formatAddress returns the port as an address string in the format ":port"
func formatAddress(port int) string {
	if port == 0 {
		return ""
	}
	return ":" + strconv.Itoa(port)
}

// Serve starts the MCP HTTP/SSE server with the given configuration,
// handling graceful shutdown on SIGINT, SIGHUP, and SIGTERM.
func Serve(ctx context.Context, mcpServer *mcp.Server, cfg *config.StaticConfig) error {
	mux := http.NewServeMux()
	wrappedMux := RequestMiddleware(mux)

	addr := formatAddress(cfg.Port)
	httpServer := &http.Server{
		Addr:    addr,
		Handler: wrappedMux,
	}

	sseServer := mcpServer.ServeSse(cfg.SSEBaseURL, httpServer)
	streamableHTTPServer := mcpServer.ServeHTTP(httpServer)
	mux.Handle(sseEndpoint, sseServer)
	mux.Handle(sseMessageEndpoint, sseServer)
	mux.Handle(mcpEndpoint, streamableHTTPServer)
	mux.HandleFunc(healthEndpoint, func(w http.ResponseWriter, _ *http.Request) {
		if mcpServer.IsHealthy() {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte("healthy")); err != nil {
				logging.Warn("write healthy response: %v", err)
			}
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
			if _, err := w.Write([]byte("unhealthy: WeCom bot client initialization failed")); err != nil {
				logging.Warn("write unhealthy response: %v", err)
			}
		}
	})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM)

	serverErr := make(chan error, 1)
	go func() {
		logging.Info("Streaming and SSE HTTP servers starting on port %s and paths /mcp, /sse, /message", addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case sig := <-sigChan:
		logging.Info("Received signal %v, initiating graceful shutdown", sig)
		cancel()
	case <-ctx.Done():
		logging.Info("Context cancelled, initiating graceful shutdown")
	case err := <-serverErr:
		logging.Error("HTTP server error: %v", err)
		return err
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	logging.Info("Shutting down HTTP server gracefully...")
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logging.Error("HTTP server shutdown error: %v", err)
		return err
	}

	logging.Info("HTTP server shutdown complete")
	return nil
}
