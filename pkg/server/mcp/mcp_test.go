package mcp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"

	"github.com/futuretea/wecom-bot-mcp-server/pkg/core/config"
)

// --- isToolEnabled tests ---

func newServerWithConfig(enabled, disabled []string) *Server {
	return &Server{
		config: &config.StaticConfig{
			EnabledTools:  enabled,
			DisabledTools: disabled,
		},
	}
}

func TestIsToolEnabled_AllEnabledByDefault(t *testing.T) {
	s := newServerWithConfig(nil, nil)
	if !s.isToolEnabled("send_text") {
		t.Fatal("expected tool to be enabled by default")
	}
}

func TestIsToolEnabled_DisabledTakesPriority(t *testing.T) {
	s := newServerWithConfig([]string{"send_text"}, []string{"send_text"})
	if s.isToolEnabled("send_text") {
		t.Fatal("expected tool to be disabled when in both lists")
	}
}

func TestIsToolEnabled_OnlyEnabled(t *testing.T) {
	s := newServerWithConfig([]string{"send_text", "send_markdown"}, nil)
	if !s.isToolEnabled("send_text") {
		t.Fatal("expected send_text to be enabled")
	}
	if s.isToolEnabled("send_image") {
		t.Fatal("expected send_image to not be enabled when not in enabled list")
	}
}

func TestIsToolEnabled_OnlyDisabled(t *testing.T) {
	s := newServerWithConfig(nil, []string{"send_text"})
	if s.isToolEnabled("send_text") {
		t.Fatal("expected send_text to be disabled")
	}
	if !s.isToolEnabled("send_markdown") {
		t.Fatal("expected send_markdown to be enabled (not in disabled list)")
	}
}

func TestNewServerUsesWeComBotAPIBaseURL(t *testing.T) {
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wecom/cgi-bin/webhook/send":
			if got := r.URL.Query().Get("key"); got != "test-key" {
				t.Errorf("send key = %q, want test-key", got)
			}
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
		case "/wecom/cgi-bin/webhook/upload_media":
			if got := r.URL.Query().Get("key"); got != "test-key" {
				t.Errorf("upload key = %q, want test-key", got)
			}
			if got := r.URL.Query().Get("type"); got != "file" {
				t.Errorf("upload type = %q, want file", got)
			}
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","type":"file","media_id":"media-id"}`))
		default:
			t.Errorf("request path = %q, want a derived webhook path", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer proxyServer.Close()

	s, err := NewServer(&config.StaticConfig{
		WeComBotKey:        "test-key",
		WeComBotAPIBaseURL: proxyServer.URL + "/wecom",
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	defer s.Close()

	if err := s.bot.SendText("hello"); err != nil {
		t.Fatalf("send text: %v", err)
	}
	media, err := s.bot.UploadMedia("file.txt", []byte("file content"))
	if err != nil {
		t.Fatalf("upload media: %v", err)
	}
	if got, want := media.MediaID, "media-id"; got != want {
		t.Errorf("media ID = %q, want %q", got, want)
	}
}

func TestWeComBotOptions_EmptyAPIBaseURLReturnsNoOptions(t *testing.T) {
	if got := weComBotOptions("", false); len(got) != 0 {
		t.Fatalf("empty API base URL options = %d, want 0", len(got))
	}
}

func TestNewServerWithInsecureSkipTLSVerify(t *testing.T) {
	proxyServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wecom/cgi-bin/webhook/send":
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
		case "/wecom/cgi-bin/webhook/upload_media":
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","type":"file","media_id":"media-id"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer proxyServer.Close()

	strictServer, err := NewServer(&config.StaticConfig{
		WeComBotKey:        "test-key",
		WeComBotAPIBaseURL: proxyServer.URL + "/wecom",
	})
	if err != nil {
		t.Fatalf("new strict server: %v", err)
	}
	defer strictServer.Close()
	if err := strictServer.bot.SendText("hello"); err == nil {
		t.Fatal("expected strict TLS verification to reject the proxy certificate for send")
	}
	if _, err := strictServer.bot.UploadMedia("file.txt", []byte("file content")); err == nil {
		t.Fatal("expected strict TLS verification to reject the proxy certificate for upload")
	}

	insecureServer, err := NewServer(&config.StaticConfig{
		WeComBotKey:                   "test-key",
		WeComBotAPIBaseURL:            proxyServer.URL + "/wecom",
		WeComBotInsecureSkipTLSVerify: true,
	})
	if err != nil {
		t.Fatalf("new insecure server: %v", err)
	}
	defer insecureServer.Close()
	if err := insecureServer.bot.SendText("hello"); err != nil {
		t.Fatalf("send text through insecure TLS proxy: %v", err)
	}
	if _, err := insecureServer.bot.UploadMedia("file.txt", []byte("file content")); err != nil {
		t.Fatalf("upload media through insecure TLS proxy: %v", err)
	}
}

func TestNewServerAllowsEmptyWeComBotAPIBaseURL(t *testing.T) {
	s, err := NewServer(&config.StaticConfig{WeComBotKey: "test-key"})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	defer s.Close()
}

// --- extractParams tests ---

func TestExtractParams_ValidMap(t *testing.T) {
	input := map[string]any{"key": "value"}
	result := extractParams(input)
	if result["key"] != "value" {
		t.Fatalf("expected 'value', got %v", result["key"])
	}
}

func TestExtractParams_NonMap(t *testing.T) {
	result := extractParams("not a map")
	if len(result) != 0 {
		t.Fatalf("expected empty map, got %v", result)
	}
}

func TestExtractParams_Nil(t *testing.T) {
	result := extractParams(nil)
	if result == nil {
		t.Fatal("expected non-nil empty map")
	}
	if len(result) != 0 {
		t.Fatalf("expected empty map, got %v", result)
	}
}

// --- NewTextResult tests ---

func TestNewTextResult_Success(t *testing.T) {
	result := NewTextResult("ok", nil)
	if result.IsError {
		t.Fatal("expected IsError to be false")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content item, got %d", len(result.Content))
	}
	tc, ok := result.Content[0].(mcpgo.TextContent)
	if !ok {
		t.Fatal("expected TextContent type")
	}
	if tc.Text != "ok" {
		t.Fatalf("expected 'ok', got %q", tc.Text)
	}
}

func TestNewTextResult_Error(t *testing.T) {
	result := NewTextResult("", errors.New("something failed"))
	if !result.IsError {
		t.Fatal("expected IsError to be true")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content item, got %d", len(result.Content))
	}
	tc, ok := result.Content[0].(mcpgo.TextContent)
	if !ok {
		t.Fatal("expected TextContent type")
	}
	if tc.Text != "something failed" {
		t.Fatalf("expected 'something failed', got %q", tc.Text)
	}
}
