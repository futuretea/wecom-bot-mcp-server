// Package cmd provides the command-line interface for the WeCom Bot MCP Server.
package cmd

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/config"
	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/logging"
	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/version"
	internalhttp "github.com/futuretea/wecom-bot-mcp-server/pkg/server/http"
	"github.com/futuretea/wecom-bot-mcp-server/pkg/server/mcp"
)

// IOStreams represents standard input, output, and error streams
type IOStreams struct {
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer
}

// bindFlags binds command-line flags to viper configuration keys
func bindFlags(cmd *cobra.Command) {
	// Map of viper config key to flag name
	flagBindings := map[string]string{
		// Server configuration
		"port":         "port",
		"sse_base_url": "sse-base-url",
		"log_level":    "log-level",
		// WeCom Bot configuration
		"wecom_bot_key":                      "wecom-bot-key",
		"wecom_bot_api_base_url":             "wecom-bot-api-base-url",
		"wecom_bot_insecure_skip_tls_verify": "wecom-bot-insecure-skip-tls-verify",
		// Tool configuration
		"enabled_tools":  "enabled-tools",
		"disabled_tools": "disabled-tools",
	}

	for key, flag := range flagBindings {
		_ = viper.BindPFlag(key, cmd.Flags().Lookup(flag))
	}
}

// NewMCPServer creates a new cobra command for the WeCom Bot MCP Server
func NewMCPServer(streams IOStreams) *cobra.Command {
	var cfgFile string

	cmd := &cobra.Command{
		Use:   "wecom-bot-mcp-server",
		Short: "WeCom Bot MCP Server - Model Context Protocol server for WeCom (WeChat Work) bot messaging",
		Long: `An MCP server for sending messages through WeCom (WeChat Work) bot webhooks.

Runs in stdio mode for direct MCP client integration, or in HTTP/SSE mode
for network access. Supports text, Markdown, image, news, and template card
messages.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			bindFlags(cmd)
			return nil
		},
		RunE: func(_ *cobra.Command, _ []string) error {
			return runServer(cfgFile, streams)
		},
	}

	// Set output streams for the command
	cmd.SetOut(streams.Out)
	cmd.SetErr(streams.ErrOut)

	// Add configuration file flag
	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file path (supports YAML)")

	// Server configuration flags
	cmd.Flags().Int("port", 0, "Port to listen on for HTTP/SSE mode (0 for stdio mode)")
	cmd.Flags().String("sse-base-url", "", "SSE public base URL to use when sending the endpoint message (e.g. https://example.com)")
	cmd.Flags().Int("log-level", 5, "Log level (0-9)")

	// WeCom Bot configuration flags
	cmd.Flags().String("wecom-bot-key", "", "WeCom bot webhook key")
	cmd.Flags().String("wecom-bot-api-base-url", "", "WeCom bot API root URL for an internal proxy")
	cmd.Flags().Bool("wecom-bot-insecure-skip-tls-verify", false, "Skip TLS verification for a trusted internal WeCom proxy")

	// Tool configuration flags
	cmd.Flags().StringSlice("enabled-tools", []string{}, "Comma-separated list of tools to enable")
	cmd.Flags().StringSlice("disabled-tools", []string{}, "Comma-separated list of tools to disable")

	// Add version command
	cmd.AddCommand(newVersionCommand(streams))

	return cmd
}

// runServer runs the MCP server with the given configuration
func runServer(cfgFile string, streams IOStreams) error {
	// Load configuration from file, environment variables, and command-line flags
	cfg, err := config.LoadConfig(cfgFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Initialize logging early with configuration
	if cfg.Port == 0 {
		// Enable stdio mode - suppress all logging to avoid interfering with MCP protocol
		logging.SetStdioMode(true)
	} else {
		// HTTP/SSE mode - initialize normal logging
		logging.Initialize(cfg.LogLevel, streams.ErrOut)
	}

	// Create MCP server
	server, err := mcp.NewServer(cfg)
	if err != nil {
		return fmt.Errorf("failed to create MCP server: %w", err)
	}
	defer server.Close()

	// Start server based on port configuration
	if cfg.Port == 0 {
		// Stdio mode - use fmt.Fprintf for startup messages as logging is disabled
		if _, err := fmt.Fprintf(streams.ErrOut, "Starting WeCom Bot MCP Server in stdio mode\n"); err != nil {
			return fmt.Errorf("write startup message: %w", err)
		}
		if _, err := fmt.Fprintf(streams.ErrOut, "Enabled tools: %v\n", server.GetEnabledTools()); err != nil {
			return fmt.Errorf("write enabled tools: %w", err)
		}
		return server.ServeStdio()
	}

	// HTTP/SSE mode - use logging
	logging.Info("Starting WeCom Bot MCP Server in HTTP/SSE mode on port %d", cfg.Port)
	logging.Info("Enabled tools: %v", server.GetEnabledTools())
	if cfg.SSEBaseURL != "" {
		logging.Info("SSE Base URL: %s", cfg.SSEBaseURL)
	}

	ctx := context.Background()
	return internalhttp.Serve(ctx, server, cfg)
}

// newVersionCommand creates the version command
func newVersionCommand(streams IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		RunE: func(_ *cobra.Command, _ []string) error {
			if _, err := fmt.Fprintf(streams.Out, "%s\n", version.GetVersionInfo()); err != nil {
				return fmt.Errorf("write version information: %w", err)
			}
			return nil
		},
	}

	// Set output streams for the command
	cmd.SetOut(streams.Out)
	cmd.SetErr(streams.ErrOut)

	return cmd
}
