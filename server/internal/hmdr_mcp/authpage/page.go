// Package authpage serves the browser sign-in page of the Heimdallr MCP
// service and proxies the public login endpoints of the Heimdallr API server.
//
// The page offers two sign-in channels: a Heimdallr account with password and
// captcha, and a personal API key with its secret. For both channels the
// browser encrypts the login payload locally with the RSA public key handed
// out by the API server and only posts the ciphertext through the proxy; the
// API key identifier of the challenge step is the session identifier the API
// server looks the personal key up by, so it is the only field forwarded in
// clear text and never the secret. The x-token the API server answers with is
// intercepted here, bound to the pending MCP session and stripped from the
// browser response before it is written back.
//
// TODO(security): the page is served over plain HTTP for local development
// only. TLS enforcement (TLS termination on the MCP entry, HSTS and an https
// requirement on auth.public-base-url), anti-phishing hardening (domain
// allowlist and service identity presentation), the full CSP beyond the
// frame-ancestors directive of /authorize, Referrer-Policy,
// Permissions-Policy, CSRF protection bound to the browser authorization
// transaction, cookie SameSite handling and rate limiting of the authorize and
// proxy routes are deliberately left for a follow-up change.
package authpage

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	"github.com/gin-gonic/gin"
)

// DefaultPathPrefix is the URL prefix the authorization routes are mounted
// under when the configuration leaves it unset.
const DefaultPathPrefix = "/mcp-auth"

// defaultProxyTimeout bounds one upstream call when the configuration leaves
// the HTTP client unset.
const defaultProxyTimeout = 30 * time.Second

// authorizePageHTML is the authorization page embedded in the binary.
//
//go:embed templates/authorize.html
var authorizePageHTML []byte

// jsEncryptScript is the browser side RSA implementation used by the page to
// encrypt the login payload. It is embedded so the page works without any
// external asset host.
//
//go:embed static/jsencrypt.min.js
var jsEncryptScript []byte

// Config is the construction input of a Handler.
type Config struct {
	// APIBaseURL is the scheme, host and port of the Heimdallr API server.
	// The proxy forwards only the fixed public login paths under this base.
	APIBaseURL string

	// PublicBaseURL is the browser reachable origin of the MCP service. It
	// forms the base of the elicitation URL handed to the client.
	PublicBaseURL string

	// PathPrefix is the URL prefix the authorization routes are mounted
	// under. Empty selects DefaultPathPrefix.
	PathPrefix string

	// Embed configures the optional cross-origin iframe embedding of the
	// authorization page. The zero value keeps the page standalone and
	// rejects every embed=1 request.
	Embed EmbedConfig

	// HTTPClient forwards the login proxy calls. Nil falls back to a private
	// default client owned by the handler.
	HTTPClient *http.Client
}

// Handler serves the authorization page and the browser facing login proxy.
type Handler struct {
	manager           *authsession.Manager
	apiBaseURL        string
	publicBaseURL     string
	pathPrefix        string
	httpClient        *http.Client
	embed             embedConfig
	authorizeTemplate *template.Template
}

// Compile-time check that Handler satisfies the extra route contract of the
// generic MCP server.
var _ genericserver.ExtraRouteRegistrar = (*Handler)(nil)

// New builds the authorization page handler.
func New(manager *authsession.Manager, cfg Config) (*Handler, error) {
	if manager == nil {
		return nil, errors.New("authpage: the session manager must not be nil")
	}
	apiBaseURL, err := normalizeBaseURL(cfg.APIBaseURL)
	if err != nil {
		return nil, fmt.Errorf("authpage: invalid API base URL: %w", err)
	}
	publicBaseURL, err := normalizeBaseURL(cfg.PublicBaseURL)
	if err != nil {
		return nil, fmt.Errorf("authpage: invalid public base URL: %w", err)
	}
	pathPrefix := strings.TrimSpace(cfg.PathPrefix)
	if pathPrefix == "" {
		pathPrefix = DefaultPathPrefix
	}
	if err := validatePathPrefix(pathPrefix); err != nil {
		return nil, fmt.Errorf("authpage: invalid path prefix: %w", err)
	}
	embedCfg, err := normalizeEmbedConfig(cfg.Embed)
	if err != nil {
		return nil, fmt.Errorf("authpage: invalid embed configuration: %w", err)
	}
	authorizeTemplate, err := template.New("authorize").Parse(string(authorizePageHTML))
	if err != nil {
		return nil, fmt.Errorf("authpage: parse authorization page template: %w", err)
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultProxyTimeout}
	}
	// Work on a private shallow copy: every proxy route is one self-contained
	// call which must never follow an upstream redirect (a 307 or 308 would
	// replay the encrypted login payload against an arbitrary location), even
	// when the caller passed a shared client with its own redirect policy.
	// The cookie jar is dropped on the copy so no upstream cookie can leak
	// from one authorization transaction to another.
	proxyClient := *httpClient
	proxyClient.Jar = nil
	proxyClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &Handler{
		manager:           manager,
		apiBaseURL:        apiBaseURL,
		publicBaseURL:     publicBaseURL,
		pathPrefix:        pathPrefix,
		httpClient:        &proxyClient,
		embed:             embedCfg,
		authorizeTemplate: authorizeTemplate,
	}, nil
}

// Register mounts the authorization page and the whitelisted proxy routes on
// the gin engine of the MCP server.
//
// It only registers routes, so rebuilding the engine runs it against the same
// stateless handler without touching the manager.
func (h *Handler) Register(router *gin.Engine) error {
	if h == nil || router == nil {
		return errors.New("authpage: cannot register routes without a handler and a router")
	}
	group := router.Group(h.pathPrefix)
	group.GET("/authorize", h.handleAuthorize)
	group.GET("/assets/jsencrypt.min.js", h.handleScript)
	group.POST("/api/captcha", h.handleCaptcha)
	group.POST("/api/public-key", h.handlePublicKey)
	group.POST("/api/login", h.handleLogin)
	group.POST("/api/sdk-challenge", h.handleSDKChallenge)
	group.POST("/api/sdk-login", h.handleSDKLogin)
	return nil
}

// AuthorizeURL returns the browser reachable URL of a pending authorization.
func (h *Handler) AuthorizeURL(eid string) string {
	if h == nil {
		return ""
	}
	return h.publicBaseURL + h.pathPrefix + "/authorize?eid=" + url.QueryEscape(eid)
}

// Close releases the idle connections of the proxy client.
func (h *Handler) Close() {
	if h == nil || h.httpClient == nil {
		return
	}
	h.httpClient.CloseIdleConnections()
}

// handleAuthorize serves the authorization page when the elicitation id is
// still pending and unexpired.
//
// Requests without the embed=1 marker keep the standalone behavior and answer
// the original JSON 410 when the link is invalid or expired. Embedded requests
// (embed=1 with an allowed parentOrigin) render the same page template in its
// embedded layout, or an embedded fatal error page for an invalid or expired
// link, and are restricted by the Content-Security-Policy frame-ancestors
// allowlist.
//
// TODO(security): add the anti-phishing presentation (service identity and
// allowed origin), the remaining CSP directives and Referrer-Policy headers
// here once the security hardening lands.
func (h *Handler) handleAuthorize(c *gin.Context) {
	setNoStore(c)
	request := parseEmbedRequest(c.Request.URL.Query())
	if !request.embedded {
		setFrameAncestors(c, frameAncestorsNone)
		if _, ok := h.manager.Pending(c.Query("eid")); !ok {
			writeJSONError(c, http.StatusGone, "the authorization link is invalid or expired")
			return
		}
		h.renderAuthorizePage(c, http.StatusOK, authorizePageViewModel{})
		return
	}

	parentOrigin, ok := h.embed.resolveOrigin(request.parentOrigin)
	if !ok {
		setFrameAncestors(c, frameAncestorsNone)
		writeJSONError(c, http.StatusForbidden, embedForbiddenMessage)
		return
	}
	setFrameAncestors(c, h.embed.frameAncestors)
	if _, ok := h.manager.Pending(c.Query("eid")); !ok {
		h.renderAuthorizePage(c, http.StatusGone,
			fatalEmbeddedAuthorizePageView(request, parentOrigin, http.StatusGone, embedFatalAuthorizeMessage))
		return
	}
	h.renderAuthorizePage(c, http.StatusOK, embeddedAuthorizePageView(request, parentOrigin))
}

// renderAuthorizePage renders the authorization page template with the given
// view model and status code.
func (h *Handler) renderAuthorizePage(c *gin.Context, status int, view authorizePageViewModel) {
	var rendered bytes.Buffer
	if err := h.authorizeTemplate.Execute(&rendered, view); err != nil {
		writeJSONError(c, http.StatusInternalServerError, "the authorization page could not be rendered")
		return
	}
	c.Data(status, "text/html; charset=utf-8", rendered.Bytes())
}

// handleScript serves the embedded JSEncrypt asset.
func (h *Handler) handleScript(c *gin.Context) {
	setNoStore(c)
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", jsEncryptScript)
}

// normalizeBaseURL validates and normalizes an origin without a trailing
// slash.
func normalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("must not be empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("must start with http:// or https://")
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
	return strings.TrimRight(trimmed, "/"), nil
}

// validatePathPrefix checks the route prefix the same way the options do.
func validatePathPrefix(pathPrefix string) error {
	if !strings.HasPrefix(pathPrefix, "/") {
		return errors.New("must start with '/'")
	}
	if pathPrefix == "/" || strings.HasSuffix(pathPrefix, "/") {
		return errors.New("must not be '/' and must not end with '/'")
	}
	return nil
}
