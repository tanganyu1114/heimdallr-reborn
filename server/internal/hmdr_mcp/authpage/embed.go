package authpage

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// contentSecurityPolicyHeader is the response header carrying the
	// frame-ancestors directive of the authorization page.
	contentSecurityPolicyHeader = "Content-Security-Policy"

	// frameAncestorsNone forbids every ancestor from framing the page.
	frameAncestorsNone = "'none'"

	// maxEmbedAllowedOrigins bounds the number of host origins allowed to
	// embed the authorization page in an iframe.
	maxEmbedAllowedOrigins = 16

	// embedForbiddenMessage is the fixed JSON message of an embedded request
	// whose origin is not allowed to frame the page.
	embedForbiddenMessage = "embedding is not allowed for this origin"

	// embedFatalAuthorizeMessage is the error text shown inside the iframe
	// when the authorization link is invalid, missing or expired.
	embedFatalAuthorizeMessage = "授权链接无效或已过期，请在对话中重新发起认证"

	// The authorize query parameters of the embedded mode. They only affect
	// presentation and host messaging.
	embedQueryEmbed        = "embed"
	embedQueryParentOrigin = "parentOrigin"
	embedQueryChrome       = "chrome"
	embedQueryAutoSize     = "autosize"
)

// EmbedConfig configures the option of the authorization page to run inside a
// cross-origin iframe of a host page.
//
// Embedding is off by default. When enabled, AllowedOrigins lists the exact
// host origins allowed to frame the page; it drives the
// Content-Security-Policy frame-ancestors allowlist and every embed request
// must name one of the normalized origins in its parentOrigin parameter.
type EmbedConfig struct {
	// Enabled turns the cross-origin iframe embedding on.
	Enabled bool

	// AllowedOrigins lists the exact http:// or https:// host origins allowed
	// to embed the page.
	AllowedOrigins []string
}

// embedConfig is the normalized embed configuration held by a Handler.
type embedConfig struct {
	enabled        bool
	allowedOrigins []string
	allowedSet     map[string]struct{}
	frameAncestors string
}

// normalizeEmbedConfig validates and normalizes the embed configuration. A
// disabled section ignores its origins and keeps the page standalone.
func normalizeEmbedConfig(cfg EmbedConfig) (embedConfig, error) {
	if !cfg.Enabled {
		return embedConfig{
			enabled:        false,
			allowedSet:     map[string]struct{}{},
			frameAncestors: frameAncestorsNone,
		}, nil
	}
	if len(cfg.AllowedOrigins) == 0 {
		return embedConfig{}, errors.New("allowed-origins must not be empty when embedding is enabled")
	}
	if len(cfg.AllowedOrigins) > maxEmbedAllowedOrigins {
		return embedConfig{}, fmt.Errorf("allowed-origins must not list more than %d origins", maxEmbedAllowedOrigins)
	}
	origins := make([]string, 0, len(cfg.AllowedOrigins))
	allowedSet := make(map[string]struct{}, len(cfg.AllowedOrigins))
	for index, raw := range cfg.AllowedOrigins {
		normalized, err := normalizeOrigin(raw)
		if err != nil {
			return embedConfig{}, fmt.Errorf("allowed-origins[%d] %q: %w", index, raw, err)
		}
		if _, exists := allowedSet[normalized]; exists {
			continue
		}
		allowedSet[normalized] = struct{}{}
		origins = append(origins, normalized)
	}
	return embedConfig{
		enabled:        true,
		allowedOrigins: origins,
		allowedSet:     allowedSet,
		frameAncestors: frameAncestorsValue(origins),
	}, nil
}

// normalizeOrigin validates and normalizes one bare http or https origin into
// the serialized form a browser reports in window.location.origin: lower case
// scheme and host, no trailing slash and no default port.
func normalizeOrigin(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("must not be empty")
	}
	if strings.Contains(trimmed, "*") {
		return "", errors.New("must not contain a wildcard")
	}
	if strings.Contains(trimmed, "#") {
		return "", errors.New("must not carry a query or a fragment")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("must start with http:// or https://")
	}
	if parsed.Opaque != "" {
		return "", errors.New("must be an absolute http:// or https:// origin")
	}
	if parsed.User != nil {
		return "", errors.New("must not carry user information")
	}
	if parsed.Host == "" {
		return "", errors.New("must carry a host")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", errors.New("must not carry a path")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", errors.New("must not carry a query or a fragment")
	}
	host := strings.ToLower(parsed.Host)
	if strings.HasSuffix(host, ":") {
		return "", errors.New("must not carry an empty port")
	}
	if scheme == "http" {
		host = strings.TrimSuffix(host, ":80")
	} else {
		host = strings.TrimSuffix(host, ":443")
	}
	if host == "" || strings.HasPrefix(host, ":") {
		return "", errors.New("must carry a host")
	}
	return scheme + "://" + host, nil
}

// frameAncestorsValue renders the allowed origins as the source list of a
// frame-ancestors directive. An empty list forbids every ancestor.
func frameAncestorsValue(origins []string) string {
	if len(origins) == 0 {
		return frameAncestorsNone
	}
	return strings.Join(origins, " ")
}

// setFrameAncestors writes the Content-Security-Policy frame-ancestors header
// of the authorization page.
func setFrameAncestors(c *gin.Context, ancestors string) {
	c.Header(contentSecurityPolicyHeader, "frame-ancestors "+ancestors)
}

// embedRequest is the presentation state requested by the query of one
// authorize request. It only affects presentation and host messaging; the
// pending validation and the proxy behavior are untouched.
type embedRequest struct {
	embedded     bool
	parentOrigin string
	chrome       bool
	autoSize     bool
}

// parseEmbedRequest reads the embed parameters of one authorize request.
// Only embed=1 enables the embedded mode; chrome and autosize default to 1 and
// every unknown parameter is ignored.
func parseEmbedRequest(query url.Values) embedRequest {
	request := embedRequest{chrome: true, autoSize: true}
	if query.Get(embedQueryEmbed) != "1" {
		return request
	}
	request.embedded = true
	request.parentOrigin = query.Get(embedQueryParentOrigin)
	if query.Get(embedQueryChrome) == "0" {
		request.chrome = false
	}
	if query.Get(embedQueryAutoSize) == "0" {
		request.autoSize = false
	}
	return request
}

// resolveOrigin checks the parentOrigin parameter against the normalized
// allowlist and returns the canonical origin to use as the postMessage target
// origin.
func (e embedConfig) resolveOrigin(raw string) (string, bool) {
	if !e.enabled {
		return "", false
	}
	normalized, err := normalizeOrigin(raw)
	if err != nil {
		return "", false
	}
	if _, ok := e.allowedSet[normalized]; !ok {
		return "", false
	}
	return normalized, true
}

// authorizePageViewModel is the presentation state rendered into the
// authorization page template. The Fatal fields are only used by the embedded
// mode, which renders the invalid or expired link state inside the iframe
// instead of answering JSON.
type authorizePageViewModel struct {
	Embedded     bool
	NoChrome     bool
	AutoSize     bool
	ParentOrigin string
	Fatal        bool
	FatalCode    int
	FatalMessage string
}

// embeddedAuthorizePageView builds the view model of a valid embedded
// authorization request.
func embeddedAuthorizePageView(request embedRequest, parentOrigin string) authorizePageViewModel {
	return authorizePageViewModel{
		Embedded:     true,
		NoChrome:     !request.chrome,
		AutoSize:     request.autoSize,
		ParentOrigin: parentOrigin,
	}
}

// fatalEmbeddedAuthorizePageView builds the view model of an embedded
// authorization request whose link is invalid or expired.
func fatalEmbeddedAuthorizePageView(request embedRequest, parentOrigin string, code int, message string) authorizePageViewModel {
	view := embeddedAuthorizePageView(request, parentOrigin)
	view.Fatal = true
	view.FatalCode = code
	view.FatalMessage = message
	return view
}
