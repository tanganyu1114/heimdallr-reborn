package authpage

import (
	"net/url"
	"strings"
	"testing"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
)

// TestNormalizeOrigin verifies the strict origin validation and the
// normalization into the serialized form browsers report.
func TestNormalizeOrigin(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "plain https origin", raw: "https://chat.example.com", want: "https://chat.example.com"},
		{name: "upper case, default port and trailing slash", raw: "  HTTPS://Chat.Example.COM:443/ ", want: "https://chat.example.com"},
		{name: "http localhost with port", raw: "http://localhost:3000/", want: "http://localhost:3000"},
		{name: "http default port is stripped", raw: "http://chat.example.com:80", want: "http://chat.example.com"},
		{name: "https non default port is kept", raw: "https://chat.example.com:8443", want: "https://chat.example.com:8443"},
		{name: "ipv6 origin", raw: "http://[::1]:3000/", want: "http://[::1]:3000"},
		{name: "empty", raw: "", wantErr: true},
		{name: "whitespace", raw: "   ", wantErr: true},
		{name: "wildcard", raw: "*", wantErr: true},
		{name: "wildcard host", raw: "https://*.example.com", wantErr: true},
		{name: "user info", raw: "https://user@chat.example.com", wantErr: true},
		{name: "user info with password", raw: "https://user:pass@chat.example.com", wantErr: true},
		{name: "path", raw: "https://chat.example.com/app", wantErr: true},
		{name: "query", raw: "https://chat.example.com?a=b", wantErr: true},
		{name: "empty query", raw: "https://chat.example.com?", wantErr: true},
		{name: "fragment", raw: "https://chat.example.com#top", wantErr: true},
		{name: "foreign scheme", raw: "ftp://chat.example.com", wantErr: true},
		{name: "missing host", raw: "https://", wantErr: true},
		{name: "opaque url", raw: "https:chat.example.com", wantErr: true},
		{name: "missing scheme", raw: "chat.example.com", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeOrigin(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("normalizeOrigin(%q) = %q, want an error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeOrigin(%q) error = %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeOrigin(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

// TestNormalizeEmbedConfig verifies the defensive embed configuration
// validation, the allowlist normalization and the frame-ancestors value.
func TestNormalizeEmbedConfig(t *testing.T) {
	disabled, err := normalizeEmbedConfig(EmbedConfig{})
	if err != nil {
		t.Fatalf("normalizeEmbedConfig(disabled) error = %v", err)
	}
	if disabled.enabled || disabled.frameAncestors != frameAncestorsNone || len(disabled.allowedOrigins) != 0 {
		t.Fatalf("disabled embed config = %+v, want disabled with frame-ancestors none", disabled)
	}

	// A disabled section ignores its origins, as the options validation does.
	if ignored, err := normalizeEmbedConfig(EmbedConfig{AllowedOrigins: []string{"*"}}); err != nil || ignored.enabled {
		t.Fatalf("normalizeEmbedConfig(disabled with origins) = (%+v, %v), want disabled", ignored, err)
	}

	if _, err := normalizeEmbedConfig(EmbedConfig{Enabled: true}); err == nil {
		t.Fatal("normalizeEmbedConfig(enabled without origins) must fail")
	}

	tooMany := make([]string, 0, maxEmbedAllowedOrigins+1)
	for i := 0; i < maxEmbedAllowedOrigins+1; i++ {
		tooMany = append(tooMany, "https://chat"+strings.Repeat("x", i)+".example.com")
	}
	if _, err := normalizeEmbedConfig(EmbedConfig{Enabled: true, AllowedOrigins: tooMany}); err == nil {
		t.Fatal("normalizeEmbedConfig(enabled with too many origins) must fail")
	}

	for _, raw := range []string{
		"", "   ", "*", "https://*.example.com", "https://user@chat.example.com",
		"https://chat.example.com/path", "https://chat.example.com?x=1",
		"https://chat.example.com#x", "ftp://chat.example.com", "https://",
	} {
		if _, err := normalizeEmbedConfig(EmbedConfig{Enabled: true, AllowedOrigins: []string{raw}}); err == nil {
			t.Fatalf("normalizeEmbedConfig(origin %q) must fail", raw)
		}
	}

	cfg, err := normalizeEmbedConfig(EmbedConfig{
		Enabled: true,
		AllowedOrigins: []string{
			" HTTPS://Chat.Example.COM:443/ ",
			"http://localhost:3000/",
			"https://chat.example.com",
		},
	})
	if err != nil {
		t.Fatalf("normalizeEmbedConfig() error = %v", err)
	}
	if !cfg.enabled {
		t.Fatal("normalizeEmbedConfig() must keep the section enabled")
	}
	wantOrigins := []string{"https://chat.example.com", "http://localhost:3000"}
	if len(cfg.allowedOrigins) != len(wantOrigins) {
		t.Fatalf("allowedOrigins = %v, want %v", cfg.allowedOrigins, wantOrigins)
	}
	for i := range wantOrigins {
		if cfg.allowedOrigins[i] != wantOrigins[i] {
			t.Fatalf("allowedOrigins[%d] = %q, want %q", i, cfg.allowedOrigins[i], wantOrigins[i])
		}
	}
	if want := "https://chat.example.com http://localhost:3000"; cfg.frameAncestors != want {
		t.Fatalf("frameAncestors = %q, want %q", cfg.frameAncestors, want)
	}

	if origin, ok := cfg.resolveOrigin("https://chat.example.com/"); !ok || origin != "https://chat.example.com" {
		t.Fatalf("resolveOrigin(trailing slash) = (%q, %v), want the normalized origin", origin, ok)
	}
	if origin, ok := cfg.resolveOrigin("HTTPS://CHAT.EXAMPLE.COM:443"); !ok || origin != "https://chat.example.com" {
		t.Fatalf("resolveOrigin(upper case) = (%q, %v), want the normalized origin", origin, ok)
	}
	if _, ok := cfg.resolveOrigin("https://evil.example.com"); ok {
		t.Fatal("resolveOrigin() must reject an origin outside the allowlist")
	}
	if _, ok := cfg.resolveOrigin(""); ok {
		t.Fatal("resolveOrigin() must reject an empty origin")
	}
	if _, ok := disabled.resolveOrigin("https://chat.example.com"); ok {
		t.Fatal("resolveOrigin() must reject every origin while embedding is disabled")
	}
}

// TestParseEmbedRequest verifies the embed query parsing and its defaults.
func TestParseEmbedRequest(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  embedRequest
	}{
		{
			name:  "no parameters",
			query: "",
			want:  embedRequest{chrome: true, autoSize: true},
		},
		{
			name:  "embed=0 stays standalone",
			query: "embed=0&parentOrigin=https%3A%2F%2Fchat.example.com&chrome=0&autosize=0",
			want:  embedRequest{chrome: true, autoSize: true},
		},
		{
			name:  "embed=true stays standalone",
			query: "embed=true",
			want:  embedRequest{chrome: true, autoSize: true},
		},
		{
			name:  "embed=1 defaults",
			query: "embed=1",
			want:  embedRequest{embedded: true, chrome: true, autoSize: true},
		},
		{
			name:  "embed=1 with parent origin",
			query: "embed=1&parentOrigin=https%3A%2F%2Fchat.example.com",
			want: embedRequest{
				embedded:     true,
				parentOrigin: "https://chat.example.com",
				chrome:       true,
				autoSize:     true,
			},
		},
		{
			name:  "chrome and autosize off",
			query: "embed=1&parentOrigin=https%3A%2F%2Fchat.example.com&chrome=0&autosize=0",
			want: embedRequest{
				embedded:     true,
				parentOrigin: "https://chat.example.com",
				chrome:       false,
				autoSize:     false,
			},
		},
		{
			name:  "unknown values keep the defaults",
			query: "embed=1&chrome=no&autosize=no&unknown=1",
			want:  embedRequest{embedded: true, chrome: true, autoSize: true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			values, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatalf("ParseQuery() error = %v", err)
			}
			if got := parseEmbedRequest(values); got != tc.want {
				t.Fatalf("parseEmbedRequest(%q) = %+v, want %+v", tc.query, got, tc.want)
			}
		})
	}
}

// TestFrameAncestorsValue verifies the frame-ancestors source list rendering.
func TestFrameAncestorsValue(t *testing.T) {
	if got := frameAncestorsValue(nil); got != frameAncestorsNone {
		t.Fatalf("frameAncestorsValue(nil) = %q, want %q", got, frameAncestorsNone)
	}
	if got := frameAncestorsValue([]string{}); got != frameAncestorsNone {
		t.Fatalf("frameAncestorsValue(empty) = %q, want %q", got, frameAncestorsNone)
	}
	if got, want := frameAncestorsValue([]string{"https://a.example.com", "https://b.example.com"}),
		"https://a.example.com https://b.example.com"; got != want {
		t.Fatalf("frameAncestorsValue() = %q, want %q", got, want)
	}
}

// TestEmbeddedAuthorizePageViews verifies the embedded page view models.
func TestEmbeddedAuthorizePageViews(t *testing.T) {
	request := embedRequest{embedded: true, chrome: false, autoSize: true}
	view := embeddedAuthorizePageView(request, "https://chat.example.com")
	if !view.Embedded || !view.NoChrome || !view.AutoSize || view.Fatal || view.FatalCode != 0 {
		t.Fatalf("embedded view = %+v, want an embedded no-chrome autosize view", view)
	}
	if view.ParentOrigin != "https://chat.example.com" {
		t.Fatalf("ParentOrigin = %q, want the validated origin", view.ParentOrigin)
	}

	fatal := fatalEmbeddedAuthorizePageView(request, "https://chat.example.com", 410, embedFatalAuthorizeMessage)
	if !fatal.Embedded || !fatal.Fatal || fatal.FatalCode != 410 || fatal.FatalMessage != embedFatalAuthorizeMessage {
		t.Fatalf("fatal view = %+v, want the embedded 410 error view", fatal)
	}
}

// TestNewRejectsInvalidEmbedConfig verifies the constructor refuses an invalid
// embed configuration and normalizes a valid one.
func TestNewRejectsInvalidEmbedConfig(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	if _, err := New(manager, Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "https://mcp.example.com",
		Embed:         EmbedConfig{Enabled: true, AllowedOrigins: []string{"*"}},
	}); err == nil {
		t.Fatal("New() with an invalid embed configuration must fail")
	}

	handler, err := New(manager, Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "https://mcp.example.com",
		Embed: EmbedConfig{
			Enabled:        true,
			AllowedOrigins: []string{"HTTPS://Chat.Example.com:443/"},
		},
	})
	if err != nil {
		t.Fatalf("New() with a valid embed configuration error = %v", err)
	}
	defer handler.Close()
	if !handler.embed.enabled {
		t.Fatal("New() must keep the embed configuration enabled")
	}
	if handler.embed.frameAncestors != "https://chat.example.com" {
		t.Fatalf("frameAncestors = %q, want the normalized origin", handler.embed.frameAncestors)
	}
}
