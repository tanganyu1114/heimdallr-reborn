package options

import (
	"net/url"
	"strings"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"

	"github.com/ClessLi/component-base/pkg/errors"
)

const (
	// DefaultAuthPathPrefix is the URL prefix the authorization page is mounted
	// under.
	DefaultAuthPathPrefix = "/mcp-auth"

	// DefaultAuthElicitWait is how long a tool call waits for the browser
	// sign-in to complete after the client accepted the elicitation URL.
	DefaultAuthElicitWait = 10 * time.Second
)

// AuthOptions configures the elicitation based sign-in of the MCP service.
//
// The section is off by default: with Enabled false every request keeps the
// existing behavior of requiring an explicit caller credential. Turning it on
// publishes the authorization page under PathPrefix, proxies the public login
// endpoints of the Heimdallr API server and lets a tool call trigger a URL
// elicitation when the request carries no credential yet.
type AuthOptions struct {
	// Enabled turns the elicitation based sign-in on.
	Enabled bool `json:"enabled" mapstructure:"enabled"`

	// PublicBaseURL is the browser reachable origin of the MCP service. It is
	// required when Enabled is true and forms the base of the elicitation URL.
	PublicBaseURL string `json:"public-base-url" mapstructure:"public-base-url"`

	// PathPrefix is the URL prefix the authorization page and its proxy routes
	// are mounted under.
	PathPrefix string `json:"path-prefix" mapstructure:"path-prefix"`

	// PendingTTL is the lifetime of a pending authorization transaction.
	PendingTTL time.Duration `json:"pending-ttl" mapstructure:"pending-ttl"`

	// SessionTTL caps the lifetime of a credential bound to an MCP session.
	SessionTTL time.Duration `json:"session-ttl" mapstructure:"session-ttl"`

	// ElicitWait is how long a tool call waits for the browser sign-in after
	// the client accepted the elicitation URL. Complete replaces a zero value
	// with DefaultAuthElicitWait; a negative value is rejected, and the
	// effective value must stay below the HTTP write timeout of the server
	// when one is configured.
	ElicitWait time.Duration `json:"elicit-wait" mapstructure:"elicit-wait"`

	// MaxPending bounds the number of pending authorizations kept in memory.
	MaxPending int `json:"max-pending" mapstructure:"max-pending"`

	// MaxSessions bounds the number of sessions with a bound credential.
	MaxSessions int `json:"max-sessions" mapstructure:"max-sessions"`
}

// NewAuthOptions returns AuthOptions with the documented defaults.
func NewAuthOptions() *AuthOptions {
	return &AuthOptions{
		Enabled:     false,
		PathPrefix:  DefaultAuthPathPrefix,
		PendingTTL:  authsession.DefaultPendingTTL,
		SessionTTL:  authsession.DefaultSessionTTL,
		ElicitWait:  DefaultAuthElicitWait,
		MaxPending:  authsession.DefaultMaxPending,
		MaxSessions: authsession.DefaultMaxSessions,
	}
}

// Validate reports the invalid auth options.
func (o *AuthOptions) Validate() []error {
	errs := make([]error, 0, 7)
	if o == nil || !o.Enabled {
		return errs
	}

	// TODO(security): require the https scheme once TLS termination and the
	// anti-phishing checks are implemented; http stays accepted for local
	// development only.
	trimmedBaseURL := strings.TrimSpace(o.PublicBaseURL)
	if trimmedBaseURL == "" {
		errs = append(errs, errors.New("--auth.public-base-url: must not be empty when auth is enabled"))
	} else if parsed, err := url.Parse(trimmedBaseURL); err != nil {
		errs = append(errs, errors.Errorf(
			"--auth.public-base-url %q: %v", o.PublicBaseURL, err))
	} else if parsed.Scheme != "http" && parsed.Scheme != "https" {
		errs = append(errs, errors.Errorf(
			"--auth.public-base-url %q: must start with http:// or https://", o.PublicBaseURL))
	} else if parsed.Host == "" {
		errs = append(errs, errors.Errorf(
			"--auth.public-base-url %q: must carry a host", o.PublicBaseURL))
	} else if parsed.Path != "" && parsed.Path != "/" {
		errs = append(errs, errors.Errorf(
			"--auth.public-base-url %q: must not carry a path", o.PublicBaseURL))
	} else if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		errs = append(errs, errors.Errorf(
			"--auth.public-base-url %q: must not carry a query or a fragment", o.PublicBaseURL))
	}

	if o.PathPrefix == "" || !strings.HasPrefix(o.PathPrefix, "/") {
		errs = append(errs, errors.Errorf(
			"--auth.path-prefix %q: must start with '/'", o.PathPrefix))
	} else if o.PathPrefix == "/" || strings.HasSuffix(o.PathPrefix, "/") {
		errs = append(errs, errors.Errorf(
			"--auth.path-prefix %q: must not be '/' and must not end with '/'", o.PathPrefix))
	}

	if o.PendingTTL <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.pending-ttl %v: must be greater than 0", o.PendingTTL))
	}
	if o.SessionTTL <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.session-ttl %v: must be greater than 0", o.SessionTTL))
	}
	if o.ElicitWait < 0 {
		errs = append(errs, errors.Errorf(
			"--auth.elicit-wait %v: must be greater than or equal to 0", o.ElicitWait))
	}
	if o.MaxPending <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.max-pending %d: must be greater than 0", o.MaxPending))
	}
	if o.MaxSessions <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.max-sessions %d: must be greater than 0", o.MaxSessions))
	}

	return errs
}

// Complete fills in the defaults that depend on the other options and hands
// back the completed section.
func (o *AuthOptions) Complete() *CompletedAuthOptions {
	if o == nil {
		return NewAuthOptions().Complete()
	}
	if o.PathPrefix == "" {
		o.PathPrefix = DefaultAuthPathPrefix
	}
	if o.PendingTTL == 0 {
		o.PendingTTL = authsession.DefaultPendingTTL
	}
	if o.SessionTTL == 0 {
		o.SessionTTL = authsession.DefaultSessionTTL
	}
	if o.ElicitWait == 0 {
		o.ElicitWait = DefaultAuthElicitWait
	}
	if o.MaxPending == 0 {
		o.MaxPending = authsession.DefaultMaxPending
	}
	if o.MaxSessions == 0 {
		o.MaxSessions = authsession.DefaultMaxSessions
	}
	return &CompletedAuthOptions{AuthOptions: o}
}

// CompletedAuthOptions is an AuthOptions with every default applied.
type CompletedAuthOptions struct {
	*AuthOptions
}

// ToCompletedConfig resolves the completed section into the configuration the
// assembly builds the session authentication from.
func (co *CompletedAuthOptions) ToCompletedConfig() *AuthConfig {
	if co == nil || co.AuthOptions == nil {
		return NewAuthOptions().Complete().ToCompletedConfig()
	}
	return &AuthConfig{
		Enabled:       co.Enabled,
		PublicBaseURL: co.PublicBaseURL,
		PathPrefix:    co.PathPrefix,
		PendingTTL:    co.PendingTTL,
		SessionTTL:    co.SessionTTL,
		ElicitWait:    co.ElicitWait,
		MaxPending:    co.MaxPending,
		MaxSessions:   co.MaxSessions,
	}
}

// AuthConfig is the resolved session authentication configuration.
type AuthConfig struct {
	// Enabled turns the elicitation based sign-in on.
	Enabled bool

	// PublicBaseURL is the browser reachable origin of the MCP service.
	PublicBaseURL string

	// PathPrefix is the URL prefix of the authorization routes.
	PathPrefix string

	// PendingTTL is the lifetime of a pending authorization transaction.
	PendingTTL time.Duration

	// SessionTTL caps the lifetime of a bound session credential.
	SessionTTL time.Duration

	// ElicitWait is how long a tool call waits for the browser sign-in. A
	// zero value selects DefaultAuthElicitWait during Complete.
	ElicitWait time.Duration

	// MaxPending bounds the number of pending authorizations.
	MaxPending int

	// MaxSessions bounds the number of bound sessions.
	MaxSessions int
}
