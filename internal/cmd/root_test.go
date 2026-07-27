package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"

	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/config"
)

func TestNewMCPServer_APIBaseURLFlagTakesPrecedence(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("WECOM_MCP_WECOM_BOT_KEY", "environment-key")
	t.Setenv("WECOM_MCP_WECOM_BOT_API_BASE_URL", "https://environment.example.com/wecom")
	t.Setenv("WECOM_MCP_WECOM_BOT_INSECURE_SKIP_TLS_VERIFY", "false")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := "wecom_bot_key: yaml-key\nwecom_bot_api_base_url: https://yaml.example.com/wecom\nwecom_bot_insecure_skip_tls_verify: false\n"
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cmd := NewMCPServer(IOStreams{
		In:     bytes.NewBuffer(nil),
		Out:    bytes.NewBuffer(nil),
		ErrOut: bytes.NewBuffer(nil),
	})
	if err := cmd.Flags().Set("wecom-bot-key", "cli-key"); err != nil {
		t.Fatalf("set bot key flag: %v", err)
	}
	if err := cmd.Flags().Set("wecom-bot-api-base-url", "https://cli.example.com/wecom"); err != nil {
		t.Fatalf("set API base URL flag: %v", err)
	}
	if err := cmd.Flags().Set("wecom-bot-insecure-skip-tls-verify", "true"); err != nil {
		t.Fatalf("set insecure TLS verification flag: %v", err)
	}
	if err := cmd.PersistentPreRunE(cmd, nil); err != nil {
		t.Fatalf("bind command flags: %v", err)
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if got, want := cfg.WeComBotAPIBaseURL, "https://cli.example.com/wecom"; got != want {
		t.Errorf("API base URL = %q, want CLI value %q", got, want)
	}
	if !cfg.WeComBotInsecureSkipTLSVerify {
		t.Error("expected CLI insecure TLS verification value")
	}
}
