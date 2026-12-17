package hmdrmcp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/options"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	localstorev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1/local"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
)

// newTestSessionAuthConfig builds the framework server configuration the
// session authentication installer expects: the transport control flow is
// already installed, as it is in the production assembly.
func newTestSessionAuthConfig() *genericserver.MCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory] {
	config := genericserver.NewMCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()
	txpv1.Install(config, "heimdallr-mcp")
	return config
}

// testSessionAuthOptions builds a valid resolved auth configuration.
func testSessionAuthOptions() *options.AuthConfig {
	return &options.AuthConfig{
		Enabled:       true,
		PublicBaseURL: "https://mcp.example.com/",
		PathPrefix:    options.DefaultAuthPathPrefix,
		PendingTTL:    3 * time.Minute,
		SessionTTL:    2 * time.Hour,
		ElicitWait:    15 * time.Second,
		MaxPending:    12,
		MaxSessions:   34,
	}
}

// testSessionAuthClientOptions builds a valid resolved client configuration.
func testSessionAuthClientOptions() *options.ClientConfig {
	return &options.ClientConfig{
		BaseURL: "http://127.0.0.1:8888",
		Timeout: 5 * time.Second,
	}
}

// TestNewSessionAuthRejectsInvalidInputs checks the installer refuses every
// missing input without touching the server configuration.
func TestNewSessionAuthRejectsInvalidInputs(t *testing.T) {
	config := newTestSessionAuthConfig()
	authCC := testSessionAuthOptions()
	clientCC := testSessionAuthClientOptions()

	if _, err := newSessionAuth(nil, authCC, clientCC); err == nil {
		t.Fatal("newSessionAuth() with a nil server config must fail")
	}
	if _, err := newSessionAuth(config, nil, clientCC); err == nil {
		t.Fatal("newSessionAuth() with a nil auth config must fail")
	}
	if _, err := newSessionAuth(config, authCC, nil); err == nil {
		t.Fatal("newSessionAuth() with a nil client config must fail")
	}
	if _, err := newSessionAuth(config, authCC, &options.ClientConfig{}); err == nil {
		t.Fatal("newSessionAuth() with an empty client base url must fail")
	}
	if len(config.ExtraRoutes) != 0 || len(config.ReceiveMiddlewares) != 1 {
		t.Fatalf("the rejected inputs changed the config: routes=%d middlewares=%d",
			len(config.ExtraRoutes), len(config.ReceiveMiddlewares))
	}
}

// TestNewSessionAuthRejectsInvalidBaseURLs checks a misconfigured origin fails
// the installation before any route or middleware is mounted.
func TestNewSessionAuthRejectsInvalidBaseURLs(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*options.AuthConfig, *options.ClientConfig)
	}{
		{
			name: "public base url with a path",
			mutate: func(authCC *options.AuthConfig, _ *options.ClientConfig) {
				authCC.PublicBaseURL = "https://mcp.example.com/mcp-auth"
			},
		},
		{
			name: "public base url with a query",
			mutate: func(authCC *options.AuthConfig, _ *options.ClientConfig) {
				authCC.PublicBaseURL = "https://mcp.example.com?tenant=a"
			},
		},
		{
			name: "client base url with a path",
			mutate: func(_ *options.AuthConfig, clientCC *options.ClientConfig) {
				clientCC.BaseURL = "http://127.0.0.1:8888/api"
			},
		},
		{
			name: "client base url without an http scheme",
			mutate: func(_ *options.AuthConfig, clientCC *options.ClientConfig) {
				clientCC.BaseURL = "127.0.0.1:8888"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := newTestSessionAuthConfig()
			authCC := testSessionAuthOptions()
			clientCC := testSessionAuthClientOptions()
			tc.mutate(authCC, clientCC)

			if _, err := newSessionAuth(config, authCC, clientCC); err == nil {
				t.Fatal("newSessionAuth() must reject the invalid configuration")
			}
			if len(config.ExtraRoutes) != 0 {
				t.Fatalf("ExtraRoutes length = %d, want 0", len(config.ExtraRoutes))
			}
			if len(config.ReceiveMiddlewares) != 1 {
				t.Fatalf("ReceiveMiddlewares length = %d, want 1", len(config.ReceiveMiddlewares))
			}
		})
	}
}

// TestNewSessionAuthMountsRoutesAndMiddleware checks the valid installation
// mounts the authorization page, prepends the session middleware, propagates
// the settings and releases the in-memory state on close.
func TestNewSessionAuthMountsRoutesAndMiddleware(t *testing.T) {
	config := newTestSessionAuthConfig()
	authCC := testSessionAuthOptions()
	clientCC := testSessionAuthClientOptions()

	state, err := newSessionAuth(config, authCC, clientCC)
	if err != nil {
		t.Fatalf("newSessionAuth() error = %v", err)
	}
	if state == nil || state.manager == nil || state.page == nil {
		t.Fatalf("newSessionAuth() = %+v, want a manager and a page", state)
	}
	if len(config.ExtraRoutes) != 1 || config.ExtraRoutes[0] != state.page {
		t.Fatalf("ExtraRoutes = %v, want the authorization page", config.ExtraRoutes)
	}
	if len(config.ReceiveMiddlewares) != 2 {
		t.Fatalf("ReceiveMiddlewares length = %d, want 2 (session auth + token guard)", len(config.ReceiveMiddlewares))
	}

	// The session middleware is the outermost one: a tool call without a
	// session is refused with ErrAuthRequired before the token guard runs.
	downstreamCalls := 0
	handler := mcp.MethodHandler(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		downstreamCalls++
		return &mcp.CallToolResult{}, nil
	})
	for i := len(config.ReceiveMiddlewares) - 1; i >= 0; i-- {
		handler = config.ReceiveMiddlewares[i](handler)
	}
	result, err := handler(context.Background(), "tools/call", &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{Name: mcpapiv1.ToolGroupGet},
	})
	if err != nil {
		t.Fatalf("composed handler error = %v, want nil", err)
	}
	frame, ok := result.(*mcp.CallToolResult)
	if !ok || frame == nil || !frame.IsError {
		t.Fatalf("composed handler result = %#v, want the session auth error frame", result)
	}
	if frame.Meta[mcpapiv1.MetaKeyErrorCode] != code.ErrAuthRequired {
		t.Fatalf("error-code = %v, want %d", frame.Meta[mcpapiv1.MetaKeyErrorCode], code.ErrAuthRequired)
	}
	if downstreamCalls != 0 {
		t.Fatalf("downstream calls = %d, want 0", downstreamCalls)
	}

	// The auth settings reach the manager.
	pending, created := state.manager.BeginAuthorization("session-settings", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}
	if got := pending.ExpiresAt.Sub(pending.CreatedAt); got != authCC.PendingTTL {
		t.Fatalf("pending TTL = %v, want %v", got, authCC.PendingTTL)
	}
	if _, err := state.manager.Bind(pending.EID, authsession.Credential{Token: "token-settings"}); err != nil {
		t.Fatalf("Bind() error = %v", err)
	}
	cred, ok := state.manager.Credential("session-settings")
	if !ok {
		t.Fatal("Credential() must return the bound credential")
	}
	if got := cred.ExpiresAt.Sub(cred.BoundAt); got != authCC.SessionTTL {
		t.Fatalf("session TTL = %v, want %v", got, authCC.SessionTTL)
	}

	// The authorize URL is built from the public origin and the prefix.
	wantURL := "https://mcp.example.com/mcp-auth/authorize?eid=eid-1"
	if got := state.page.AuthorizeURL("eid-1"); got != wantURL {
		t.Fatalf("AuthorizeURL() = %q, want %q", got, wantURL)
	}

	state.close()
	state.close()
	var nilState *sessionAuth
	nilState.close()
	if _, ok := state.manager.Credential("session-settings"); ok {
		t.Fatal("close() must drop the bound credential")
	}
	if _, created := state.manager.BeginAuthorization("session-after-close", "group_get"); created {
		t.Fatal("close() must close the manager")
	}
}

// TestBizHooksShutdownClosesSessionAuth verifies Shutdown releases the
// in-memory authorizations and credentials of the session authentication.
func TestBizHooksShutdownClosesSessionAuth(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	pending, created := manager.BeginAuthorization("session-hooks", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}
	if _, err := manager.Bind(pending.EID, authsession.Credential{Token: "token-hooks"}); err != nil {
		t.Fatalf("Bind() error = %v", err)
	}

	newClient := func() (*http.Client, error) { return &http.Client{}, nil }
	hooks := newBizHooks("http://127.0.0.1:8888", newClient,
		localstorev1.NewConnectivityAnswers(nil, nil), false, &sessionAuth{manager: manager})
	if err := hooks.Shutdown(); err != nil {
		t.Fatalf("Shutdown() error = %v, want nil", err)
	}
	if err := hooks.Shutdown(); err != nil {
		t.Fatalf("second Shutdown() error = %v, want nil", err)
	}
	if _, ok := manager.Credential("session-hooks"); ok {
		t.Fatal("Shutdown() must drop the bound credential")
	}
	if _, created := manager.BeginAuthorization("session-after-shutdown", "group_get"); created {
		t.Fatal("Shutdown() must close the session manager")
	}

	// Without auth the hooks shut down cleanly as well.
	plain := newBizHooks("http://127.0.0.1:8888", newClient,
		localstorev1.NewConnectivityAnswers(nil, nil), false, nil)
	if err := plain.Shutdown(); err != nil {
		t.Fatalf("Shutdown() without auth error = %v, want nil", err)
	}
}
