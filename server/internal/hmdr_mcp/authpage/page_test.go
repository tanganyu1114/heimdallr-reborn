package authpage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	"github.com/gin-gonic/gin"
)

// newTestHandler builds a handler with the documented test configuration.
func newTestHandler(t *testing.T, manager *authsession.Manager, cfg Config) *Handler {
	t.Helper()
	if cfg.PublicBaseURL == "" {
		cfg.PublicBaseURL = "https://mcp.example.com"
	}
	if cfg.PathPrefix == "" {
		cfg.PathPrefix = DefaultPathPrefix
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	handler, err := New(manager, cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(handler.Close)
	return handler
}

// newTestRouter mounts the handler on a fresh gin engine.
func newTestRouter(t *testing.T, handler *Handler) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if err := handler.Register(router); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return router
}

// serve performs one request against the router.
func serve(router http.Handler, method, target string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

// TestNewValidatesConfig verifies the constructor rejects unusable inputs.
func TestNewValidatesConfig(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	valid := Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "https://mcp.example.com",
		PathPrefix:    "/mcp-auth",
	}

	if _, err := New(nil, valid); err == nil {
		t.Fatal("New() with a nil manager must fail")
	}

	invalid := []struct {
		name string
		cfg  Config
	}{
		{
			name: "an empty API base url",
			cfg:  Config{APIBaseURL: "", PublicBaseURL: valid.PublicBaseURL, PathPrefix: valid.PathPrefix},
		},
		{
			name: "an API base url with a foreign scheme",
			cfg:  Config{APIBaseURL: "ftp://127.0.0.1:8888", PublicBaseURL: valid.PublicBaseURL, PathPrefix: valid.PathPrefix},
		},
		{
			name: "an API base url without a host",
			cfg:  Config{APIBaseURL: "http://", PublicBaseURL: valid.PublicBaseURL, PathPrefix: valid.PathPrefix},
		},
		{
			name: "an API base url with a path",
			cfg:  Config{APIBaseURL: "http://127.0.0.1:8888/api", PublicBaseURL: valid.PublicBaseURL, PathPrefix: valid.PathPrefix},
		},
		{
			name: "an API base url with a query",
			cfg:  Config{APIBaseURL: "http://127.0.0.1:8888/?a=b", PublicBaseURL: valid.PublicBaseURL, PathPrefix: valid.PathPrefix},
		},
		{
			name: "an empty public base url",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: "", PathPrefix: valid.PathPrefix},
		},
		{
			name: "a public base url without a scheme",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: "mcp.example.com", PathPrefix: valid.PathPrefix},
		},
		{
			name: "a public base url with a query",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: "https://mcp.example.com/?a=b", PathPrefix: valid.PathPrefix},
		},
		{
			name: "a public base url with a path",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: "https://mcp.example.com/prefix", PathPrefix: valid.PathPrefix},
		},
		{
			name: "a public base url with a fragment",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: "https://mcp.example.com/#fragment", PathPrefix: valid.PathPrefix},
		},
		{
			name: "a path prefix without a leading slash",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: valid.PublicBaseURL, PathPrefix: "mcp-auth"},
		},
		{
			name: "the root as path prefix",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: valid.PublicBaseURL, PathPrefix: "/"},
		},
		{
			name: "a path prefix with a trailing slash",
			cfg:  Config{APIBaseURL: valid.APIBaseURL, PublicBaseURL: valid.PublicBaseURL, PathPrefix: "/mcp-auth/"},
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(manager, tc.cfg); err == nil {
				t.Fatalf("New() with %+v must fail", tc.cfg)
			}
		})
	}

	// The path prefix defaults to DefaultPathPrefix and a trailing slash of
	// the origins is trimmed.
	handler, err := New(manager, Config{
		APIBaseURL:    "http://127.0.0.1:8888/",
		PublicBaseURL: "https://mcp.example.com/",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer handler.Close()
	if handler.apiBaseURL != "http://127.0.0.1:8888" {
		t.Fatalf("apiBaseURL = %q, want the trimmed address", handler.apiBaseURL)
	}
	if handler.pathPrefix != DefaultPathPrefix {
		t.Fatalf("pathPrefix = %q, want %q", handler.pathPrefix, DefaultPathPrefix)
	}
	if handler.httpClient == nil {
		t.Fatal("a nil HTTPClient must fall back to a private default client")
	}
	if handler.httpClient.Timeout != defaultProxyTimeout {
		t.Fatalf("fallback client timeout = %v, want %v", handler.httpClient.Timeout, defaultProxyTimeout)
	}
	if err := handler.httpClient.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("fallback CheckRedirect() error = %v, want http.ErrUseLastResponse", err)
	}
}

// TestNewDisablesRedirectsOnTheProxyClient verifies the constructor works on a
// private copy of the injected HTTP client, keeps its timeout and never follows
// redirects.
func TestNewDisablesRedirectsOnTheProxyClient(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	shared := &http.Client{
		Timeout: 7 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return nil
		},
	}
	handler, err := New(manager, Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "https://mcp.example.com",
		HTTPClient:    shared,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer handler.Close()

	if handler.httpClient == shared {
		t.Fatal("New() must work on a private copy of the caller HTTP client")
	}
	if handler.httpClient.Timeout != 7*time.Second {
		t.Fatalf("proxy client timeout = %v, want 7s", handler.httpClient.Timeout)
	}
	if err := handler.httpClient.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("proxy CheckRedirect() error = %v, want http.ErrUseLastResponse", err)
	}
	if shared.CheckRedirect == nil {
		t.Fatal("New() must not mutate the caller HTTP client")
	}
	if err := shared.CheckRedirect(&http.Request{}, nil); err != nil {
		t.Fatalf("the redirect policy of the caller client changed: %v", err)
	}
}

// TestAuthorizePageDoesNotPersistOrLogCredentials verifies the embedded page
// relies on no browser storage, no cookie access and no console logging, and
// wipes the clear text credential fields right after encrypting them.
func TestAuthorizePageDoesNotPersistOrLogCredentials(t *testing.T) {
	page := string(authorizePageHTML)
	for _, forbidden := range []string{
		"localStorage", "sessionStorage", "indexedDB", "document.cookie", "console.",
	} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("the authorization page must not reference %q", forbidden)
		}
	}
	for _, needle := range []string{
		"credentials: 'omit'", "passwordInput.value = ''", "captchaInput.value = ''",
		"apiSecretInput.value = ''",
	} {
		if !strings.Contains(page, needle) {
			t.Fatalf("the authorization page does not contain %q", needle)
		}
	}
}

// TestRegisterRejectsNilInputs verifies the registrar contract handles nil
// receivers and routers instead of panicking.
func TestRegisterRejectsNilInputs(t *testing.T) {
	var nilHandler *Handler
	if err := nilHandler.Register(gin.New()); err == nil {
		t.Fatal("Register() on a nil handler must fail")
	}
	handler := newTestHandler(t, authsession.NewManager(authsession.Settings{}), Config{
		APIBaseURL: "http://127.0.0.1:8888",
	})
	if err := handler.Register(nil); err == nil {
		t.Fatal("Register() with a nil router must fail")
	}
	if _, ok := interface{}(handler).(genericserver.ExtraRouteRegistrar); !ok {
		t.Fatal("Handler must implement genericserver.ExtraRouteRegistrar")
	}
}

// TestAuthorizeURL verifies the elicitation URL format.
func TestAuthorizeURL(t *testing.T) {
	handler := newTestHandler(t, authsession.NewManager(authsession.Settings{}), Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "https://mcp.example.com/",
		PathPrefix:    "/mcp-auth",
	})
	if got, want := handler.AuthorizeURL("eid-123"), "https://mcp.example.com/mcp-auth/authorize?eid=eid-123"; got != want {
		t.Fatalf("AuthorizeURL() = %q, want %q", got, want)
	}

	custom := newTestHandler(t, authsession.NewManager(authsession.Settings{}), Config{
		APIBaseURL:    "http://127.0.0.1:8888",
		PublicBaseURL: "http://127.0.0.1:8890",
		PathPrefix:    "/custom/auth",
	})
	if got, want := custom.AuthorizeURL("a+b"), "http://127.0.0.1:8890/custom/auth/authorize?eid=a%2Bb"; got != want {
		t.Fatalf("AuthorizeURL() = %q, want %q", got, want)
	}

	var nilHandler *Handler
	if got := nilHandler.AuthorizeURL("eid-123"); got != "" {
		t.Fatalf("AuthorizeURL() on nil = %q, want empty", got)
	}
}

// TestAuthorizePageAndAssetRoutes verifies the page and the embedded asset
// are served only for a pending authorization and are never cached.
func TestAuthorizePageAndAssetRoutes(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	pending, created := manager.BeginAuthorization("session-a", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}
	handler := newTestHandler(t, manager, Config{APIBaseURL: "http://127.0.0.1:1"})
	router := newTestRouter(t, handler)

	t.Run("a valid eid serves the page", func(t *testing.T) {
		response := serve(router, http.MethodGet, "/mcp-auth/authorize?eid="+pending.EID, nil, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
		}
		if got := response.Header().Get("X-Frame-Options"); got != "" {
			t.Fatalf("X-Frame-Options = %q, want no denying header", got)
		}
		if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
			t.Fatalf("Content-Type = %q, want text/html", contentType)
		}
		body := response.Body.String()
		for _, needle := range []string{
			"assets/jsencrypt.min.js",
			"api/captcha",
			"api/public-key",
			"api/login",
			"api/sdk-challenge",
			"api/sdk-login",
			"认证完成，请返回对话继续操作",
			`data-hmdr-embed="0"`,
			`data-hmdr-chrome="1"`,
			`data-hmdr-autosize="0"`,
			`data-hmdr-parent-origin=""`,
			`data-hmdr-fatal-code="0"`,
		} {
			if !strings.Contains(body, needle) {
				t.Fatalf("the page body does not contain %q", needle)
			}
		}
		if strings.Contains(body, `class="embed"`) {
			t.Fatal("a standalone request must not render the embed layout state")
		}
	})

	t.Run("an unknown eid answers gone", func(t *testing.T) {
		response := serve(router, http.MethodGet, "/mcp-auth/authorize?eid=unknown", nil, nil)
		if response.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
		}
		if strings.Contains(response.Body.String(), "login-form") {
			t.Fatal("an unknown eid must not serve the page")
		}
	})

	t.Run("a missing eid answers gone", func(t *testing.T) {
		response := serve(router, http.MethodGet, "/mcp-auth/authorize", nil, nil)
		if response.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", response.Code)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
		}
	})

	t.Run("an expired eid answers gone", func(t *testing.T) {
		current := time.Now()
		expiring := authsession.NewManager(authsession.Settings{
			PendingTTL: time.Minute,
			Now:        func() time.Time { return current },
		})
		expiredPending, created := expiring.BeginAuthorization("session-a", "group_get")
		if !created {
			t.Fatal("BeginAuthorization() must create a pending")
		}
		expiringHandler := newTestHandler(t, expiring, Config{APIBaseURL: "http://127.0.0.1:1"})
		expiringRouter := newTestRouter(t, expiringHandler)

		current = current.Add(2 * time.Minute)
		response := serve(expiringRouter, http.MethodGet, "/mcp-auth/authorize?eid="+expiredPending.EID, nil, nil)
		if response.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", response.Code)
		}
	})

	t.Run("the embedded script is served", func(t *testing.T) {
		response := serve(router, http.MethodGet, "/mcp-auth/assets/jsencrypt.min.js", nil, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "javascript") {
			t.Fatalf("Content-Type = %q, want javascript", contentType)
		}
		body := response.Body.String()
		if !strings.Contains(body, "JSEncrypt") || !strings.Contains(body, "MIT License") {
			t.Fatal("the script must carry the library and its license header")
		}
	})
}

// newEmbedTestHandler builds a handler with the embedded mode enabled and the
// given allowlist.
func newEmbedTestHandler(t *testing.T, manager *authsession.Manager, origins ...string) *Handler {
	t.Helper()
	return newTestHandler(t, manager, Config{
		APIBaseURL: "http://127.0.0.1:1",
		Embed: EmbedConfig{
			Enabled:        true,
			AllowedOrigins: origins,
		},
	})
}

// TestAuthorizePageEmbedMode verifies the embedded request matrix: the
// embedded page, the presentation parameters, the origin allowlist and the
// forbidden and fatal answers.
func TestAuthorizePageEmbedMode(t *testing.T) {
	manager, pending := newPendingAuth(t)
	handler := newEmbedTestHandler(t, manager,
		"https://chat.example.com",
		"https://CHAT2.example.com:443/",
	)
	router := newTestRouter(t, handler)
	allowlist := "frame-ancestors https://chat.example.com https://chat2.example.com"

	t.Run("a valid embedded request serves the embedded page and allowlist CSP", func(t *testing.T) {
		target := "/mcp-auth/authorize?eid=" + pending.EID +
			"&embed=1&parentOrigin=https%3A%2F%2Fchat.example.com"
		response := serve(router, http.MethodGet, target, nil, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != allowlist {
			t.Fatalf("Content-Security-Policy = %q, want %q", got, allowlist)
		}
		if got := response.Header().Get("X-Frame-Options"); got != "" {
			t.Fatalf("X-Frame-Options = %q, want no denying header", got)
		}
		if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
			t.Fatalf("Content-Type = %q, want text/html", contentType)
		}
		body := response.Body.String()
		for _, needle := range []string{
			`class="embed"`,
			`data-hmdr-embed="1"`,
			`data-hmdr-chrome="1"`,
			`data-hmdr-autosize="1"`,
			`data-hmdr-parent-origin="https://chat.example.com"`,
			`data-hmdr-fatal-code="0"`,
			`id="login-form"`,
			"assets/jsencrypt.min.js",
			"认证完成，请返回对话继续操作",
		} {
			if !strings.Contains(body, needle) {
				t.Fatalf("the embedded page body does not contain %q", needle)
			}
		}
	})

	t.Run("another allowlisted origin is normalized", func(t *testing.T) {
		target := "/mcp-auth/authorize?eid=" + pending.EID +
			"&embed=1&parentOrigin=HTTPS%3A%2F%2FCHAT2.EXAMPLE.COM%3A443%2F"
		response := serve(router, http.MethodGet, target, nil, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != allowlist {
			t.Fatalf("Content-Security-Policy = %q, want %q", got, allowlist)
		}
		body := response.Body.String()
		if !strings.Contains(body, `data-hmdr-parent-origin="https://chat2.example.com"`) {
			t.Fatal("the embedded page must carry the normalized parent origin")
		}
	})

	t.Run("chrome=0 and autosize=0 are reflected in the rendered attributes", func(t *testing.T) {
		target := "/mcp-auth/authorize?eid=" + pending.EID +
			"&embed=1&parentOrigin=https%3A%2F%2Fchat.example.com&chrome=0&autosize=0"
		response := serve(router, http.MethodGet, target, nil, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
		body := response.Body.String()
		for _, needle := range []string{
			`class="embed no-chrome"`,
			`data-hmdr-chrome="0"`,
			`data-hmdr-autosize="0"`,
		} {
			if !strings.Contains(body, needle) {
				t.Fatalf("the embedded page body does not contain %q", needle)
			}
		}
		if strings.Contains(body, `data-hmdr-autosize="1"`) {
			t.Fatal("autosize=0 must not render the autosize flag as enabled")
		}
	})

	t.Run("a missing or disallowed parent origin answers forbidden", func(t *testing.T) {
		for _, target := range []string{
			"/mcp-auth/authorize?eid=" + pending.EID + "&embed=1",
			"/mcp-auth/authorize?eid=" + pending.EID + "&embed=1&parentOrigin=",
			"/mcp-auth/authorize?eid=" + pending.EID + "&embed=1&parentOrigin=https%3A%2F%2Fevil.example.com",
			"/mcp-auth/authorize?eid=" + pending.EID + "&embed=1&parentOrigin=not-an-origin",
		} {
			response := serve(router, http.MethodGet, target, nil, nil)
			if response.Code != http.StatusForbidden {
				t.Fatalf("target %q: status = %d, want 403", target, response.Code)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
				t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
			}
			if strings.Contains(response.Body.String(), "login-form") {
				t.Fatalf("target %q: a forbidden embed must not serve the page", target)
			}
			var payload struct {
				Code int    `json:"code"`
				Msg  string `json:"msg"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("target %q: decode forbidden answer: %v", target, err)
			}
			if payload.Code != http.StatusForbidden || payload.Msg != embedForbiddenMessage {
				t.Fatalf("target %q: forbidden payload = %+v, want code 403 and %q", target, payload, embedForbiddenMessage)
			}
		}
	})

	t.Run("embed=1 is forbidden when embedding is disabled", func(t *testing.T) {
		disabledHandler := newTestHandler(t, manager, Config{APIBaseURL: "http://127.0.0.1:1"})
		disabledRouter := newTestRouter(t, disabledHandler)
		target := "/mcp-auth/authorize?eid=" + pending.EID +
			"&embed=1&parentOrigin=https%3A%2F%2Fchat.example.com"
		response := serve(disabledRouter, http.MethodGet, target, nil, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", response.Code)
		}
		if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
		}
		var payload struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode forbidden answer: %v", err)
		}
		if payload.Code != http.StatusForbidden || payload.Msg != embedForbiddenMessage {
			t.Fatalf("forbidden payload = %+v, want code 403 and %q", payload, embedForbiddenMessage)
		}
		if strings.Contains(response.Body.String(), "login-form") {
			t.Fatal("a forbidden embed must not serve the page")
		}
	})

	t.Run("an invalid embedded link renders the embedded fatal error page", func(t *testing.T) {
		for _, target := range []string{
			"/mcp-auth/authorize?eid=unknown&embed=1&parentOrigin=https%3A%2F%2Fchat.example.com",
			"/mcp-auth/authorize?embed=1&parentOrigin=https%3A%2F%2Fchat.example.com",
		} {
			response := serve(router, http.MethodGet, target, nil, nil)
			if response.Code != http.StatusGone {
				t.Fatalf("target %q: status = %d, want 410", target, response.Code)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Content-Security-Policy"); got != allowlist {
				t.Fatalf("Content-Security-Policy = %q, want %q", got, allowlist)
			}
			if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
				t.Fatalf("Content-Type = %q, want text/html", contentType)
			}
			body := response.Body.String()
			for _, needle := range []string{
				`class="embed"`,
				`data-hmdr-embed="1"`,
				`data-hmdr-fatal-code="410"`,
				`data-hmdr-fatal-message="` + embedFatalAuthorizeMessage + `"`,
				embedFatalAuthorizeMessage,
				`data-hmdr-parent-origin="https://chat.example.com"`,
			} {
				if !strings.Contains(body, needle) {
					t.Fatalf("the fatal embedded page does not contain %q", needle)
				}
			}
			for _, forbidden := range []string{`id="login-form"`, `id="apikey-form"`, "<form"} {
				if strings.Contains(body, forbidden) {
					t.Fatalf("the fatal embedded page must not contain %q", forbidden)
				}
			}
		}
	})

	t.Run("an expired embedded link renders the embedded fatal error page", func(t *testing.T) {
		current := time.Now()
		expiring := authsession.NewManager(authsession.Settings{
			PendingTTL: time.Minute,
			Now:        func() time.Time { return current },
		})
		expiredPending, created := expiring.BeginAuthorization("session-a", "group_get")
		if !created {
			t.Fatal("BeginAuthorization() must create a pending")
		}
		expiringHandler := newEmbedTestHandler(t, expiring, "https://chat.example.com")
		expiringRouter := newTestRouter(t, expiringHandler)
		current = current.Add(2 * time.Minute)

		target := "/mcp-auth/authorize?eid=" + expiredPending.EID +
			"&embed=1&parentOrigin=https%3A%2F%2Fchat.example.com"
		response := serve(expiringRouter, http.MethodGet, target, nil, nil)
		if response.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", response.Code)
		}
		if !strings.Contains(response.Body.String(), `data-hmdr-fatal-code="410"`) {
			t.Fatal("an expired embedded link must render the fatal error page")
		}
	})
}

// TestAuthorizePageEmbedProtocol verifies the static postMessage bridge and
// its credential safety invariants.
func TestAuthorizePageEmbedProtocol(t *testing.T) {
	page := string(authorizePageHTML)
	for _, needle := range []string{
		"postMessage",
		"heimdallr-mcp-auth",
		"heimdallr-mcp-auth-host",
		"BRIDGE_VERSION = 1",
		"parentOrigin",
		"ResizeObserver",
		"reportResize",
		"reportSuccess",
		"reportFormError",
		"window.parent !== window",
		"userName",
		"expiresAt",
		"channel",
		"retryable",
		"host-request",
		"'ready'",
		"'state'",
		"'resize'",
		"'success'",
		"'error'",
		"'cancelled'",
		"'cancel'",
		"'loading'",
		"'submitting'",
	} {
		if !strings.Contains(page, needle) {
			t.Fatalf("the authorization page does not contain %q", needle)
		}
	}
	if strings.Contains(page, "'*'") {
		t.Fatal("the authorization page must not use a wildcard postMessage target origin")
	}
	if strings.Contains(page, "token") {
		t.Fatal("the authorization page must not reference a token")
	}
	for _, forbidden := range []string{
		"localStorage", "sessionStorage", "indexedDB", "document.cookie", "console.",
	} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("the authorization page must not reference %q", forbidden)
		}
	}
}
