package options

import (
	"fmt"
	"testing"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
)

// TestNewAuthOptionsDefaults verifies the documented defaults of the auth
// section.
func TestNewAuthOptionsDefaults(t *testing.T) {
	options := NewAuthOptions()

	if options.Enabled {
		t.Fatal("the auth section must be off by default")
	}
	if options.PublicBaseURL != "" {
		t.Fatalf("PublicBaseURL = %q, want empty", options.PublicBaseURL)
	}
	if options.PathPrefix != DefaultAuthPathPrefix {
		t.Fatalf("PathPrefix = %q, want %q", options.PathPrefix, DefaultAuthPathPrefix)
	}
	if options.PendingTTL != authsession.DefaultPendingTTL {
		t.Fatalf("PendingTTL = %v, want %v", options.PendingTTL, authsession.DefaultPendingTTL)
	}
	if options.SessionTTL != authsession.DefaultSessionTTL {
		t.Fatalf("SessionTTL = %v, want %v", options.SessionTTL, authsession.DefaultSessionTTL)
	}
	if options.MaxPending != authsession.DefaultMaxPending {
		t.Fatalf("MaxPending = %d, want %d", options.MaxPending, authsession.DefaultMaxPending)
	}
	if options.MaxSessions != authsession.DefaultMaxSessions {
		t.Fatalf("MaxSessions = %d, want %d", options.MaxSessions, authsession.DefaultMaxSessions)
	}
	if options.Embed == nil {
		t.Fatal("the embed section must be initialized by default")
	}
	if options.Embed.Enabled || options.Embed.AllowedOrigins != nil {
		t.Fatalf("Embed = %+v, want a disabled section with a nil allowlist", options.Embed)
	}
}

// TestAuthOptionsCompleteFillsDefaults verifies the zero values of a decoded
// section are replaced by the documented defaults and that nil values do not
// panic.
func TestAuthOptionsCompleteFillsDefaults(t *testing.T) {
	options := &AuthOptions{}
	completed := options.Complete()

	if options.PathPrefix != DefaultAuthPathPrefix ||
		options.PendingTTL != authsession.DefaultPendingTTL ||
		options.SessionTTL != authsession.DefaultSessionTTL ||
		options.MaxPending != authsession.DefaultMaxPending ||
		options.MaxSessions != authsession.DefaultMaxSessions {
		t.Fatalf("Complete() left zero values: %+v", options)
	}
	if options.Embed == nil || options.Embed.Enabled || options.Embed.AllowedOrigins != nil {
		t.Fatalf("Complete() must fill a disabled embed section: %+v", options.Embed)
	}
	if completed == nil || completed.AuthOptions != options {
		t.Fatalf("Complete() = %+v, want a wrapper around the options", completed)
	}
	config := completed.ToCompletedConfig()
	if config.PathPrefix != DefaultAuthPathPrefix || config.Enabled {
		t.Fatalf("ToCompletedConfig() = %+v, want the resolved defaults", config)
	}
	if config.Embed.Enabled || config.Embed.AllowedOrigins != nil {
		t.Fatalf("ToCompletedConfig().Embed = %+v, want the disabled default", config.Embed)
	}

	var nilOptions *AuthOptions
	nilCompleted := nilOptions.Complete()
	if nilCompleted == nil || nilCompleted.AuthOptions == nil {
		t.Fatal("Complete() on nil must return a completed section")
	}
	if nilCompleted.AuthOptions.Enabled {
		t.Fatal("Complete() on nil must keep the section disabled")
	}
	if nilCompleted.AuthOptions.Embed == nil {
		t.Fatal("Complete() on nil must fill the embed section")
	}

	var nilCompletedOptions *CompletedAuthOptions
	if config := nilCompletedOptions.ToCompletedConfig(); config == nil || config.Enabled {
		t.Fatalf("ToCompletedConfig() on nil = %+v, want the resolved defaults", config)
	}
}

// TestAuthOptionsEmbedConfigMapping verifies the resolved embed configuration
// carries a private copy of the configured allowlist.
func TestAuthOptionsEmbedConfigMapping(t *testing.T) {
	options := NewAuthOptions()
	options.Enabled = true
	options.PublicBaseURL = "https://mcp.example.com"
	options.Embed.Enabled = true
	options.Embed.AllowedOrigins = []string{"https://chat.example.com", "https://CHAT2.example.com:443/"}

	config := options.Complete().ToCompletedConfig()
	if !config.Embed.Enabled {
		t.Fatal("ToCompletedConfig() must propagate the embed switch")
	}
	if len(config.Embed.AllowedOrigins) != 2 ||
		config.Embed.AllowedOrigins[0] != "https://chat.example.com" ||
		config.Embed.AllowedOrigins[1] != "https://CHAT2.example.com:443/" {
		t.Fatalf("Embed.AllowedOrigins = %v, want the configured origins", config.Embed.AllowedOrigins)
	}
	config.Embed.AllowedOrigins[0] = "https://mutated.example.com"
	if options.Embed.AllowedOrigins[0] != "https://chat.example.com" {
		t.Fatal("ToCompletedConfig() must copy the allowed origins slice")
	}
}

// TestAuthOptionsValidate verifies the invalid combinations are reported
// before the server starts.
func TestAuthOptionsValidate(t *testing.T) {
	enabled := func() *AuthOptions {
		options := NewAuthOptions()
		options.Enabled = true
		options.PublicBaseURL = "https://mcp.example.com"
		return options
	}
	enabledWithEmbed := func(origins ...string) *AuthOptions {
		options := enabled()
		options.Embed.Enabled = true
		options.Embed.AllowedOrigins = origins
		return options
	}

	tests := []struct {
		name     string
		options  *AuthOptions
		wantErrs int
	}{
		{
			name:    "the defaults are valid",
			options: NewAuthOptions(),
		},
		{
			name: "a disabled section ignores an empty base url",
			options: &AuthOptions{
				Enabled: false,
			},
		},
		{
			name:    "the enabled section with a base url is valid",
			options: enabled(),
		},
		{
			name: "the enabled section requires a base url",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = ""
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the enabled section accepts a trailing slash on the base url",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "https://mcp.example.com/"
				return options
			}(),
		},
		{
			name: "the enabled section rejects a foreign scheme",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "ftp://mcp.example.com"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the enabled section rejects a base url without a host",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "https://"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the enabled section rejects a base url carrying a path",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "https://mcp.example.com/mcp-auth"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the enabled section rejects a base url carrying a query",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "https://mcp.example.com?tenant=a"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the enabled section rejects a base url carrying a fragment",
			options: func() *AuthOptions {
				options := enabled()
				options.PublicBaseURL = "https://mcp.example.com#start"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the path prefix must start with a slash",
			options: func() *AuthOptions {
				options := enabled()
				options.PathPrefix = "mcp-auth"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the path prefix must not be the root",
			options: func() *AuthOptions {
				options := enabled()
				options.PathPrefix = "/"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the path prefix must not end with a slash",
			options: func() *AuthOptions {
				options := enabled()
				options.PathPrefix = "/mcp-auth/"
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the pending ttl must be positive",
			options: func() *AuthOptions {
				options := enabled()
				options.PendingTTL = -time.Minute
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the session ttl must be positive",
			options: func() *AuthOptions {
				options := enabled()
				options.SessionTTL = -time.Minute
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the max pending must be positive",
			options: func() *AuthOptions {
				options := enabled()
				options.MaxPending = -1
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "the max sessions must be positive",
			options: func() *AuthOptions {
				options := enabled()
				options.MaxSessions = -1
				return options
			}(),
			wantErrs: 1,
		},
		{
			name:    "the enabled embed section accepts several origins",
			options: enabledWithEmbed("https://chat.example.com", "http://localhost:3000/"),
		},
		{
			name:    "the enabled embed section accepts upper case and the default port",
			options: enabledWithEmbed("HTTPS://Chat.Example.com:443/"),
		},
		{
			name:     "the enabled embed section requires allowed origins",
			options:  enabledWithEmbed(),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects a wildcard origin",
			options:  enabledWithEmbed("*"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects a wildcard host",
			options:  enabledWithEmbed("https://*.example.com"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an origin with a path",
			options:  enabledWithEmbed("https://chat.example.com/app"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an origin with a query",
			options:  enabledWithEmbed("https://chat.example.com?tenant=a"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an origin with a fragment",
			options:  enabledWithEmbed("https://chat.example.com#start"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an origin with user information",
			options:  enabledWithEmbed("https://user@chat.example.com"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects a foreign scheme",
			options:  enabledWithEmbed("ftp://chat.example.com"),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an empty origin",
			options:  enabledWithEmbed(""),
			wantErrs: 1,
		},
		{
			name:     "the enabled embed section rejects an origin without a host",
			options:  enabledWithEmbed("https://"),
			wantErrs: 1,
		},
		{
			name: "the enabled embed section bounds the number of origins",
			options: func() *AuthOptions {
				options := enabled()
				options.Embed.Enabled = true
				for i := 0; i <= maxAuthEmbedAllowedOrigins; i++ {
					options.Embed.AllowedOrigins = append(options.Embed.AllowedOrigins,
						fmt.Sprintf("https://chat%d.example.com", i))
				}
				return options
			}(),
			wantErrs: 1,
		},
		{
			name: "a disabled auth section ignores the embed options",
			options: func() *AuthOptions {
				options := NewAuthOptions()
				options.Embed.Enabled = true
				options.Embed.AllowedOrigins = []string{"*"}
				return options
			}(),
		},
		{
			name: "a disabled embed section ignores invalid origins",
			options: func() *AuthOptions {
				options := enabled()
				options.Embed.AllowedOrigins = []string{"*"}
				return options
			}(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(tc.options.Validate()); got != tc.wantErrs {
				t.Fatalf("got %d errors, want %d: %v", got, tc.wantErrs, tc.options.Validate())
			}
		})
	}
}

// TestOptionsValidateRejectsAuthPrefixMatchingMCPPath verifies the auth routes
// cannot collide with the MCP entry path.
func TestOptionsValidateRejectsAuthPrefixMatchingMCPPath(t *testing.T) {
	options := NewOptions()
	if errs := options.Validate(); len(errs) != 0 {
		t.Fatalf("the default options must be valid, got %v", errs)
	}

	options.Auth.Enabled = true
	options.Auth.PublicBaseURL = "https://mcp.example.com"
	options.Auth.PathPrefix = "/mcp"
	options.MCPServing.MCPPath = "/mcp"
	if errs := options.Validate(); len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
}
