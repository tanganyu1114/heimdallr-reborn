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

	// maxAuthEmbedAllowedOrigins bounds the number of host origins allowed to
	// embed the authorization page in an iframe.
	maxAuthEmbedAllowedOrigins = 16
)

// AuthOptions configures the elicitation based sign-in of the MCP service.
//
// The section is off by default: with Enabled false no authorization page is
// mounted and a tool call without a caller sign-in fails with error code
// 140101. Turning it on publishes the authorization page under PathPrefix,
// proxies the public sign-in endpoints of the Heimdallr API server (account
// with password and captcha, or personal API key and secret) and lets a tool
// call trigger a URL elicitation when the session has no bound credential yet.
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

	// MaxPending bounds the number of pending authorizations kept in memory.
	MaxPending int `json:"max-pending" mapstructure:"max-pending"`

	// MaxSessions bounds the number of sessions with a bound credential.
	MaxSessions int `json:"max-sessions" mapstructure:"max-sessions"`

	// Embed configures the optional cross-origin iframe embedding of the
	// authorization page. It is off by default.
	Embed *AuthEmbedOptions `json:"embed" mapstructure:"embed"`
}

// AuthEmbedOptions configures the cross-origin iframe embedding of the
// authorization page.
//
// The section is off by default: with Enabled false every authorize request
// carrying the embed=1 marker answers HTTP 403 and the page keeps serving the
// standalone layout. Turning it on requires AllowedOrigins, the exact host
// origins allowed to frame the page; the list drives the
// Content-Security-Policy frame-ancestors allowlist and every embedded request
// must name one of those origins in its parentOrigin parameter.
type AuthEmbedOptions struct {
	// Enabled turns the iframe embedding of the authorization page on.
	Enabled bool `json:"enabled" mapstructure:"enabled"`

	// AllowedOrigins lists the exact host origins allowed to embed the page,
	// each a bare http:// or https:// origin without wildcard, user info, path,
	// query or fragment. It is required when Enabled is true.
	AllowedOrigins []string `json:"allowed-origins" mapstructure:"allowed-origins"`
}

// NewAuthOptions returns AuthOptions with the documented defaults.
func NewAuthOptions() *AuthOptions {
	return &AuthOptions{
		Enabled:     false,
		PathPrefix:  DefaultAuthPathPrefix,
		PendingTTL:  authsession.DefaultPendingTTL,
		SessionTTL:  authsession.DefaultSessionTTL,
		MaxPending:  authsession.DefaultMaxPending,
		MaxSessions: authsession.DefaultMaxSessions,
		Embed:       &AuthEmbedOptions{},
	}
}

// Validate reports the invalid auth options.
func (o *AuthOptions) Validate() []error {
	errs := make([]error, 0, 6)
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
	if o.MaxPending <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.max-pending %d: must be greater than 0", o.MaxPending))
	}
	if o.MaxSessions <= 0 {
		errs = append(errs, errors.Errorf(
			"--auth.max-sessions %d: must be greater than 0", o.MaxSessions))
	}
	if o.Embed != nil && o.Embed.Enabled {
		errs = append(errs, o.Embed.validate()...)
	}

	return errs
}

// validate reports the invalid embed options when embedding is enabled.
func (o *AuthEmbedOptions) validate() []error {
	errs := make([]error, 0, 2)
	if len(o.AllowedOrigins) == 0 {
		errs = append(errs, errors.New(
			"--auth.embed.allowed-origins: must not be empty when auth.embed.enabled is true"))
	}
	if len(o.AllowedOrigins) > maxAuthEmbedAllowedOrigins {
		errs = append(errs, errors.Errorf(
			"--auth.embed.allowed-origins: must not list more than %d origins", maxAuthEmbedAllowedOrigins))
	}
	for index, origin := range o.AllowedOrigins {
		if err := validateAuthEmbedOrigin(origin); err != nil {
			errs = append(errs, errors.Errorf(
				"--auth.embed.allowed-origins[%d] %q: %v", index, origin, err))
		}
	}
	return errs
}

// validateAuthEmbedOrigin checks one allowed embed origin is a bare http or
// https origin without wildcard, user info, path, query or fragment.
func validateAuthEmbedOrigin(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("must not be empty")
	}
	if strings.Contains(trimmed, "*") {
		return errors.New("must not contain a wildcard")
	}
	if strings.Contains(trimmed, "#") {
		return errors.New("must not carry a query or a fragment")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return err
	}
	// TODO(security): require the https scheme in production once TLS
	// termination and the anti-phishing checks land; http stays accepted for
	// local development only.
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("must start with http:// or https://")
	}
	if parsed.User != nil {
		return errors.New("must not carry user information")
	}
	if parsed.Host == "" {
		return errors.New("must carry a host")
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return errors.New("must not carry an empty port")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return errors.New("must not carry a path")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return errors.New("must not carry a query or a fragment")
	}
	return nil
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
	if o.MaxPending == 0 {
		o.MaxPending = authsession.DefaultMaxPending
	}
	if o.MaxSessions == 0 {
		o.MaxSessions = authsession.DefaultMaxSessions
	}
	if o.Embed == nil {
		o.Embed = &AuthEmbedOptions{}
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
	embed := AuthEmbedConfig{}
	if co.Embed != nil {
		embed.Enabled = co.Embed.Enabled
		if len(co.Embed.AllowedOrigins) > 0 {
			embed.AllowedOrigins = append([]string(nil), co.Embed.AllowedOrigins...)
		}
	}
	return &AuthConfig{
		Enabled:       co.Enabled,
		PublicBaseURL: co.PublicBaseURL,
		PathPrefix:    co.PathPrefix,
		PendingTTL:    co.PendingTTL,
		SessionTTL:    co.SessionTTL,
		MaxPending:    co.MaxPending,
		MaxSessions:   co.MaxSessions,
		Embed:         embed,
	}
}

// AuthEmbedConfig is the resolved iframe embedding configuration.
type AuthEmbedConfig struct {
	// Enabled turns the iframe embedding of the authorization page on.
	Enabled bool

	// AllowedOrigins lists the exact host origins allowed to embed the page.
	AllowedOrigins []string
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

	// MaxPending bounds the number of pending authorizations.
	MaxPending int

	// MaxSessions bounds the number of bound sessions.
	MaxSessions int

	// Embed is the resolved iframe embedding configuration.
	Embed AuthEmbedConfig
}
