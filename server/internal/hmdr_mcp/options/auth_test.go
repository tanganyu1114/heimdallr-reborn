package options

import (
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
	if options.ElicitWait != DefaultAuthElicitWait {
		t.Fatalf("ElicitWait = %v, want %v", options.ElicitWait, DefaultAuthElicitWait)
	}
	if options.MaxPending != authsession.DefaultMaxPending {
		t.Fatalf("MaxPending = %d, want %d", options.MaxPending, authsession.DefaultMaxPending)
	}
	if options.MaxSessions != authsession.DefaultMaxSessions {
		t.Fatalf("MaxSessions = %d, want %d", options.MaxSessions, authsession.DefaultMaxSessions)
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
		options.ElicitWait != DefaultAuthElicitWait ||
		options.MaxPending != authsession.DefaultMaxPending ||
		options.MaxSessions != authsession.DefaultMaxSessions {
		t.Fatalf("Complete() left zero values: %+v", options)
	}
	if completed == nil || completed.AuthOptions != options {
		t.Fatalf("Complete() = %+v, want a wrapper around the options", completed)
	}
	config := completed.ToCompletedConfig()
	if config.PathPrefix != DefaultAuthPathPrefix || config.Enabled {
		t.Fatalf("ToCompletedConfig() = %+v, want the resolved defaults", config)
	}

	var nilOptions *AuthOptions
	nilCompleted := nilOptions.Complete()
	if nilCompleted == nil || nilCompleted.AuthOptions == nil {
		t.Fatal("Complete() on nil must return a completed section")
	}
	if nilCompleted.AuthOptions.Enabled {
		t.Fatal("Complete() on nil must keep the section disabled")
	}

	var nilCompletedOptions *CompletedAuthOptions
	if config := nilCompletedOptions.ToCompletedConfig(); config == nil || config.Enabled {
		t.Fatalf("ToCompletedConfig() on nil = %+v, want the resolved defaults", config)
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
			name: "the elicit wait must not be negative",
			options: func() *AuthOptions {
				options := enabled()
				options.ElicitWait = -time.Second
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

// TestOptionsValidateRejectsElicitWaitBeyondWriteTimeout verifies the elicit
// wait cannot outlive the HTTP write timeout that bounds the response.
func TestOptionsValidateRejectsElicitWaitBeyondWriteTimeout(t *testing.T) {
	options := NewOptions()
	if errs := options.Validate(); len(errs) != 0 {
		t.Fatalf("the default options must be valid, got %v", errs)
	}

	options.Auth.Enabled = true
	options.Auth.PublicBaseURL = "https://mcp.example.com"
	options.Auth.ElicitWait = 2 * time.Minute
	options.GenericServerRunOptions.HTTPWriteTimeout = time.Minute
	if errs := options.Validate(); len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}

	options.Auth.ElicitWait = 30 * time.Second
	if errs := options.Validate(); len(errs) != 0 {
		t.Fatalf("got %d errors, want 0: %v", len(errs), errs)
	}

	// A zero elicit wait resolves to the default before the comparison.
	options.Auth.ElicitWait = 0
	options.GenericServerRunOptions.HTTPWriteTimeout = 5 * time.Second
	if errs := options.Validate(); len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
}
