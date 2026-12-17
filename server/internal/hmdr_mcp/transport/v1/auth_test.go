package v1

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// testAuthorizeURL builds the authorization URL of the middleware tests.
func testAuthorizeURL(eid string) string {
	return "https://mcp.example.com/mcp-auth/authorize?eid=" + url.QueryEscape(eid)
}

// testAuthConfig builds the middleware configuration of the tests.
func testAuthConfig(wait time.Duration) SessionAuthConfig {
	return SessionAuthConfig{ElicitWait: wait, AuthorizeURL: testAuthorizeURL}
}

// fixedSessionTransport wraps a transport so its connections report a fixed
// session identifier. The in-memory transport of the SDK reports none, while
// the session based flow keys on the identifier the Streamable HTTP transport
// assigns.
type fixedSessionTransport struct {
	inner mcp.Transport
	id    string
}

// Connect returns the wrapped connection reporting the fixed identifier.
func (t fixedSessionTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	conn, err := t.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return fixedSessionConnection{Connection: conn, id: t.id}, nil
}

// fixedSessionConnection overrides the session identifier of a connection.
type fixedSessionConnection struct {
	mcp.Connection
	id string
}

// SessionID returns the fixed identifier of the connection.
func (c fixedSessionConnection) SessionID() string { return c.id }

// newTestServerSession connects a real server session on an in-memory
// transport reporting the given identifier, so the middleware sees a genuine
// *mcp.ServerSession carrying the identifier.
func newTestServerSession(t *testing.T, id string) *mcp.ServerSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "session-auth-test", Version: "test"}, nil)
	_, serverTransport := mcp.NewInMemoryTransports()
	session, err := server.Connect(context.Background(), fixedSessionTransport{inner: serverTransport, id: id}, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Logf("session.Close() error = %v", err)
		}
	})
	if got := session.ID(); got != id {
		t.Fatalf("session.ID() = %q, want %q", got, id)
	}
	return session
}

// newAuthToolCall builds a tools/call request bound to a session.
func newAuthToolCall(
	session *mcp.ServerSession,
	tool string,
	header http.Header,
	meta mcp.Meta,
) *mcp.CallToolRequest {
	req := &mcp.CallToolRequest{
		Session: session,
		Params:  &mcp.CallToolParamsRaw{Name: tool, Meta: meta},
	}
	if header != nil {
		req.Extra = &mcp.RequestExtra{Header: header}
	}
	return req
}

// newAuthResourceRead builds a resources/read request bound to a session.
func newAuthResourceRead(
	session *mcp.ServerSession,
	uri string,
	header http.Header,
	meta mcp.Meta,
) *mcp.ReadResourceRequest {
	req := &mcp.ReadResourceRequest{
		Session: session,
		Params:  &mcp.ReadResourceParams{URI: uri, Meta: meta},
	}
	if header != nil {
		req.Extra = &mcp.RequestExtra{Header: header}
	}
	return req
}

// authNextCall records one invocation of the downstream handler.
type authNextCall struct {
	ctx    context.Context
	method string
	req    mcp.Request
}

// recordingNext records every invocation of a downstream handler and answers
// with a fixed result, a fixed failure or a custom reply.
type recordingNext struct {
	calls   []authNextCall
	result  mcp.Result
	err     error
	handler func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error)
}

// handle records the call and delegates to the configured reply.
func (r *recordingNext) handle(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
	r.calls = append(r.calls, authNextCall{ctx: ctx, method: method, req: req})
	if r.handler != nil {
		return r.handler(ctx, method, req)
	}
	if r.result != nil || r.err != nil {
		return r.result, r.err
	}
	return &mcp.CallToolResult{}, nil
}

// successToolResult builds a successful tool answer.
func successToolResult() *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ok"}}}
}

// bindSessionCredential binds a token to a session as the sign-in proxy would.
func bindSessionCredential(t *testing.T, manager *authsession.Manager, sessionID, tokenValue string) {
	t.Helper()
	pending, created := manager.BeginAuthorization(sessionID, mcpapiv1.ToolGroupGet)
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}
	bound, err := manager.Bind(pending.EID, authsession.Credential{Token: tokenValue, UserName: "alice"})
	if err != nil {
		t.Fatalf("Bind() error = %v", err)
	}
	if bound != sessionID {
		t.Fatalf("Bind() session = %q, want %q", bound, sessionID)
	}
}

// requireAuthRequiredFrame asserts the result is the documented ErrAuthRequired
// tool error frame and returns it with the readable content.
func requireAuthRequiredFrame(t *testing.T, result mcp.Result) (*mcp.CallToolResult, string) {
	t.Helper()
	frame, ok := result.(*mcp.CallToolResult)
	if !ok || frame == nil {
		t.Fatalf("result = %T, want a *mcp.CallToolResult", result)
	}
	text := failureTextOf(t, frame)
	if got := frame.Meta[mcpapiv1.MetaKeyErrorCode]; got != code.ErrAuthRequired {
		t.Fatalf("error-code = %v, want %d", got, code.ErrAuthRequired)
	}
	if got := frame.Meta[mcpapiv1.MetaKeyErrorNamespace]; got != code.Namespace {
		t.Fatalf("error-namespace = %v, want %s", got, code.Namespace)
	}
	if got := frame.Meta[mcpapiv1.MetaKeyRetryable]; got != false {
		t.Fatalf("retryable = %v, want false", got)
	}
	return frame, text
}

// TestSessionAuthMiddlewareExplicitTokenWins checks an explicit caller token
// reaches the downstream layers untouched and never triggers an elicitation,
// even when the session already carries a bound credential.
func TestSessionAuthMiddlewareExplicitTokenWins(t *testing.T) {
	cases := []struct {
		name   string
		method string
		header http.Header
		meta   mcp.Meta
		read   bool
	}{
		{
			name:   "dedicated header",
			header: http.Header{token.HeaderName: {"explicit-header"}},
		},
		{
			name:   "bearer token",
			header: http.Header{token.AuthorizationHeader: {"Bearer explicit-bearer"}},
		},
		{
			name: "protocol meta",
			meta: mcp.Meta{token.MetaKey: "explicit-meta"},
		},
		{
			name:   "resource read header",
			method: resourcesReadMethod,
			header: http.Header{token.HeaderName: {"explicit-read"}},
			read:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			bindSessionCredential(t, manager, "session-explicit", "session-token")
			session := newTestServerSession(t, "session-explicit")
			method := tc.method
			if method == "" {
				method = toolsCallMethod
			}

			var req mcp.Request
			if tc.read {
				req = newAuthResourceRead(session, "heimdallr://agents", tc.header, tc.meta)
			} else {
				req = newAuthToolCall(session, mcpapiv1.ToolGroupGet, tc.header, tc.meta)
			}

			elicitCalls := 0
			middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
				func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
					elicitCalls++
					return &mcp.ElicitResult{Action: elicitActionAccept}, nil
				})
			downstream := &recordingNext{result: successToolResult()}

			result, err := middleware(downstream.handle)(context.Background(), method, req)
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			if result != downstream.result {
				t.Fatalf("middleware() result = %#v, want the downstream result", result)
			}
			if elicitCalls != 0 {
				t.Fatalf("elicit calls = %d, want 0", elicitCalls)
			}
			if len(downstream.calls) != 1 {
				t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
			}
			if _, found := token.FromContext(downstream.calls[0].ctx); found {
				t.Fatal("the middleware must not inject the session credential when an explicit token is present")
			}
		})
	}
}

// TestSessionAuthMiddlewareInjectsBoundCredential checks a request without an
// explicit token runs with the bound credential in its context and triggers no
// elicitation.
func TestSessionAuthMiddlewareInjectsBoundCredential(t *testing.T) {
	cases := []struct {
		name   string
		method string
		read   bool
	}{
		{name: "tool call", method: toolsCallMethod},
		{name: "resource read", method: resourcesReadMethod, read: true},
		{name: "other method", method: "tools/list"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			bindSessionCredential(t, manager, "session-bound", "session-token")
			session := newTestServerSession(t, "session-bound")

			var req mcp.Request
			if tc.read {
				req = newAuthResourceRead(session, "heimdallr://agents", nil, nil)
			} else {
				req = newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)
			}

			elicitCalls := 0
			middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
				func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
					elicitCalls++
					return &mcp.ElicitResult{Action: elicitActionAccept}, nil
				})
			downstream := &recordingNext{result: successToolResult()}

			result, err := middleware(downstream.handle)(context.Background(), tc.method, req)
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			if result != downstream.result {
				t.Fatalf("middleware() result = %#v, want the downstream result", result)
			}
			if elicitCalls != 0 {
				t.Fatalf("elicit calls = %d, want 0", elicitCalls)
			}
			if len(downstream.calls) != 1 {
				t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
			}
			got, ok := token.FromContext(downstream.calls[0].ctx)
			if !ok || got != "session-token" {
				t.Fatalf("downstream token = (%q, %t), want (\"session-token\", true)", got, ok)
			}
		})
	}
}

// TestSessionAuthMiddlewareResourceReadChain verifies the resource path through
// the middleware and the token guard together: an explicit token wins, a bound
// session credential flows through the context and a request with neither
// keeps the legacy ErrAuthTokenMissing protocol error.
func TestSessionAuthMiddlewareResourceReadChain(t *testing.T) {
	t.Run("bound session credential", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		bindSessionCredential(t, manager, "session-read", "session-read-token")
		session := newTestServerSession(t, "session-read")

		elicitCalls := 0
		auth := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				elicitCalls++
				return &mcp.ElicitResult{Action: elicitActionAccept}, nil
			})
		downstream := &recordingNext{}
		handler := auth(NewTokenGuard()(downstream.handle))

		result, err := handler(context.Background(), resourcesReadMethod,
			newAuthResourceRead(session, "heimdallr://agents", nil, nil))
		if err != nil {
			t.Fatalf("handler() error = %v, want nil", err)
		}
		if result == nil {
			t.Fatal("handler() returned no result")
		}
		if elicitCalls != 0 {
			t.Fatalf("elicit calls = %d, want 0", elicitCalls)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		got, ok := token.FromContext(downstream.calls[0].ctx)
		if !ok || got != "session-read-token" {
			t.Fatalf("downstream token = (%q, %t), want (\"session-read-token\", true)", got, ok)
		}
	})

	t.Run("explicit token wins over the session credential", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		bindSessionCredential(t, manager, "session-read", "session-read-token")
		session := newTestServerSession(t, "session-read")

		auth := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				t.Fatal("the explicit token must not trigger an elicitation")
				return nil, nil
			})
		downstream := &recordingNext{}
		handler := auth(NewTokenGuard()(downstream.handle))

		header := http.Header{token.HeaderName: {"explicit-read-token"}}
		if _, err := handler(context.Background(), resourcesReadMethod,
			newAuthResourceRead(session, "heimdallr://agents", header, nil)); err != nil {
			t.Fatalf("handler() error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
		got, ok := token.FromContext(downstream.calls[0].ctx)
		if !ok || got != "explicit-read-token" {
			t.Fatalf("downstream token = (%q, %t), want (\"explicit-read-token\", true)", got, ok)
		}
	})

	t.Run("no token keeps the protocol error", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newTestServerSession(t, "session-read")

		elicitCalls := 0
		auth := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				elicitCalls++
				return &mcp.ElicitResult{Action: elicitActionAccept}, nil
			})
		downstream := &recordingNext{}
		handler := auth(NewTokenGuard()(downstream.handle))

		result, err := handler(context.Background(), resourcesReadMethod,
			newAuthResourceRead(session, "heimdallr://agents", nil, nil))
		if result != nil {
			t.Fatalf("handler() result = %#v, want nil", result)
		}
		if !code.IsCode(err, code.ErrAuthTokenMissing) {
			t.Fatalf("handler() error = %v, want code %d", err, code.ErrAuthTokenMissing)
		}
		if elicitCalls != 0 {
			t.Fatalf("elicit calls = %d, want 0", elicitCalls)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})
}

// TestSessionAuthMiddlewareWithoutSession checks a tool call that carries no
// session identifier is refused with ErrAuthRequired while every other method
// passes through.
func TestSessionAuthMiddlewareWithoutSession(t *testing.T) {
	t.Run("tool call with an empty session id", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newTestServerSession(t, "")
		elicitCalls := 0
		middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				elicitCalls++
				return &mcp.ElicitResult{Action: elicitActionAccept}, nil
			})
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
			newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, token.HeaderName) || !strings.Contains(text, "no MCP session") {
			t.Fatalf("frame text = %q, want the session guidance and the %s header", text, token.HeaderName)
		}
		if elicitCalls != 0 {
			t.Fatalf("elicit calls = %d, want 0", elicitCalls)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("tool call with a nil session", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				t.Fatal("a request without a session must not elicit")
				return nil, nil
			})
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
			newAuthToolCall(nil, mcpapiv1.ToolGroupGet, nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, token.HeaderName) {
			t.Fatalf("frame text = %q, want the %s header guidance", text, token.HeaderName)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("nil request tool call", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				t.Fatal("a nil request must not elicit")
				return nil, nil
			})
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, nil)
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, token.HeaderName) {
			t.Fatalf("frame text = %q, want the %s header guidance", text, token.HeaderName)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("other method without a session", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newTestServerSession(t, "")
		elicitCalls := 0
		middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				elicitCalls++
				return &mcp.ElicitResult{Action: elicitActionAccept}, nil
			})
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), resourcesReadMethod,
			newAuthResourceRead(session, "heimdallr://agents", nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		if result == nil || len(downstream.calls) != 1 {
			t.Fatalf("middleware() result = %#v with %d downstream calls, want a pass through", result, len(downstream.calls))
		}
		if elicitCalls != 0 {
			t.Fatalf("elicit calls = %d, want 0", elicitCalls)
		}
		if _, found := token.FromContext(downstream.calls[0].ctx); found {
			t.Fatal("the middleware must not inject a token for a session without a credential")
		}
	})

	t.Run("nil request other method", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
			func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				t.Fatal("a nil request must not elicit")
				return nil, nil
			})
		downstream := &recordingNext{}

		if _, err := middleware(downstream.handle)(context.Background(), "initialize", nil); err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
	})
}

// TestSessionAuthMiddlewareElicitsAndBindsCredential checks a tool call without
// credential triggers the URL elicitation with the documented parameters and,
// once the browser sign-in binds the credential, runs the call with the bound
// token.
func TestSessionAuthMiddlewareElicitsAndBindsCredential(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newTestServerSession(t, "session-elicits")

	var gotSession *mcp.ServerSession
	var gotParams *mcp.ElicitParams
	elicitCalls := 0
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(2*time.Second),
		func(_ context.Context, s *mcp.ServerSession, p *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			elicitCalls++
			gotSession = s
			gotParams = p
			if _, ok := manager.Pending(p.ElicitationID); !ok {
				t.Fatal("the pending authorization must exist while the client elicits")
			}
			if _, err := manager.Bind(p.ElicitationID, authsession.Credential{
				Token:    "bound-token",
				UserName: "alice",
			}); err != nil {
				t.Fatalf("Bind() error = %v", err)
			}
			return &mcp.ElicitResult{Action: elicitActionAccept}, nil
		})
	downstream := &recordingNext{result: successToolResult()}
	req := newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)

	result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	if result != downstream.result {
		t.Fatalf("middleware() result = %#v, want the downstream result", result)
	}
	if elicitCalls != 1 {
		t.Fatalf("elicit calls = %d, want 1", elicitCalls)
	}
	if gotSession != session {
		t.Fatal("the elicitation must target the session of the request")
	}
	if gotParams == nil {
		t.Fatal("the elicitation carried no parameters")
	}
	if gotParams.Mode != elicitModeURL {
		t.Fatalf("elicit mode = %q, want %q", gotParams.Mode, elicitModeURL)
	}
	if gotParams.ElicitationID == "" {
		t.Fatal("the elicitation carries no identifier")
	}
	if gotParams.URL != testAuthorizeURL(gotParams.ElicitationID) {
		t.Fatalf("elicit url = %q, want %q", gotParams.URL, testAuthorizeURL(gotParams.ElicitationID))
	}
	if gotParams.Message != elicitMessage {
		t.Fatalf("elicit message = %q, want %q", gotParams.Message, elicitMessage)
	}
	if _, ok := manager.Pending(gotParams.ElicitationID); ok {
		t.Fatal("the pending authorization must be consumed by the bind")
	}
	if len(downstream.calls) != 1 {
		t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
	}
	if downstream.calls[0].req != req {
		t.Fatal("the downstream call must receive the original request")
	}
	got, ok := token.FromContext(downstream.calls[0].ctx)
	if !ok || got != "bound-token" {
		t.Fatalf("downstream token = (%q, %t), want (\"bound-token\", true)", got, ok)
	}
}

// TestSessionAuthMiddlewareWaitsForBrowserSignIn checks an accepted elicitation
// waits for a browser sign-in completed after the client accepted the request.
func TestSessionAuthMiddlewareWaitsForBrowserSignIn(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newTestServerSession(t, "session-wait")
	bound := make(chan error, 1)

	middleware := newSessionAuthMiddleware(manager, testAuthConfig(2*time.Second),
		func(_ context.Context, _ *mcp.ServerSession, p *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			eid := p.ElicitationID
			go func() {
				time.Sleep(20 * time.Millisecond)
				_, err := manager.Bind(eid, authsession.Credential{Token: "woken-token", UserName: "alice"})
				bound <- err
			}()
			return &mcp.ElicitResult{Action: elicitActionAccept}, nil
		})
	downstream := &recordingNext{result: successToolResult()}

	result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	if bindErr := <-bound; bindErr != nil {
		t.Fatalf("Bind() error = %v", bindErr)
	}
	if result != downstream.result {
		t.Fatalf("middleware() result = %#v, want the downstream result", result)
	}
	if len(downstream.calls) != 1 {
		t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
	}
	got, ok := token.FromContext(downstream.calls[0].ctx)
	if !ok || got != "woken-token" {
		t.Fatalf("downstream token = (%q, %t), want (\"woken-token\", true)", got, ok)
	}
}

// TestSessionAuthMiddlewareRefusesUnacceptedElicitation verifies every failed
// or unaccepted elicitation cancels the pending authorization and answers with
// the ErrAuthRequired frame that names the explicit token fallback.
func TestSessionAuthMiddlewareRefusesUnacceptedElicitation(t *testing.T) {
	cases := []struct {
		name     string
		result   *mcp.ElicitResult
		err      error
		wantText []string
	}{
		{
			name:     "the client cannot elicit",
			err:      errors.New("client does not support url elicitation"),
			wantText: []string{"client does not support url elicitation", token.HeaderName},
		},
		{
			name:     "the user declines",
			result:   &mcp.ElicitResult{Action: "decline"},
			wantText: []string{`"decline"`, token.HeaderName},
		},
		{
			name:     "the user cancels",
			result:   &mcp.ElicitResult{Action: "cancel"},
			wantText: []string{`"cancel"`, token.HeaderName},
		},
		{
			name:     "the client returns no result",
			result:   nil,
			wantText: []string{`""`, token.HeaderName},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			session := newTestServerSession(t, "session-refused")
			eid := ""
			middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
				func(_ context.Context, _ *mcp.ServerSession, p *mcp.ElicitParams) (*mcp.ElicitResult, error) {
					eid = p.ElicitationID
					return tc.result, tc.err
				})
			downstream := &recordingNext{}

			result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
				newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
			if err != nil {
				t.Fatalf("middleware() error = %v, want a tool error frame without a protocol error", err)
			}
			_, text := requireAuthRequiredFrame(t, result)
			for _, want := range tc.wantText {
				if !strings.Contains(text, want) {
					t.Fatalf("frame text = %q, want it to contain %q", text, want)
				}
			}
			if eid == "" {
				t.Fatal("the middleware elicited without an identifier")
			}
			if _, ok := manager.Pending(eid); ok {
				t.Fatal("the pending authorization must be canceled")
			}
			if _, ok := manager.Credential("session-refused"); ok {
				t.Fatal("no credential may be bound")
			}
			if len(downstream.calls) != 0 {
				t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
			}
		})
	}
}

// TestSessionAuthMiddlewareWithoutAuthorizeURL verifies a missing authorize URL
// cancels the pending authorization before any elicitation is sent.
func TestSessionAuthMiddlewareWithoutAuthorizeURL(t *testing.T) {
	cases := []struct {
		name         string
		authorizeURL func(eid string) string
	}{
		{name: "nil builder", authorizeURL: nil},
		{name: "blank builder", authorizeURL: func(string) string { return "   " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			session := newTestServerSession(t, "session-unconfigured")
			elicitCalls := 0
			middleware := newSessionAuthMiddleware(manager, SessionAuthConfig{
				ElicitWait:   time.Second,
				AuthorizeURL: tc.authorizeURL,
			}, func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
				elicitCalls++
				return &mcp.ElicitResult{Action: elicitActionAccept}, nil
			})
			downstream := &recordingNext{}

			result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
				newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			_, text := requireAuthRequiredFrame(t, result)
			if !strings.Contains(text, "not configured") || !strings.Contains(text, token.HeaderName) {
				t.Fatalf("frame text = %q, want the missing page guidance and the %s header", text, token.HeaderName)
			}
			if elicitCalls != 0 {
				t.Fatalf("elicit calls = %d, want 0", elicitCalls)
			}
			if len(downstream.calls) != 0 {
				t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
			}
			if _, created := manager.BeginAuthorization("session-unconfigured", "retry"); !created {
				t.Fatal("the failed start must cancel its pending authorization")
			}
		})
	}
}

// TestSessionAuthMiddlewareHandlesToolCallWithoutParams verifies a defensive
// tool call without parameters renders the error frame without panicking.
func TestSessionAuthMiddlewareHandlesToolCallWithoutParams(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newTestServerSession(t, "session-no-params")
	eid := ""
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
		func(_ context.Context, _ *mcp.ServerSession, p *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			eid = p.ElicitationID
			return &mcp.ElicitResult{Action: "decline"}, nil
		})
	downstream := &recordingNext{}

	req := &mcp.CallToolRequest{Session: session}
	result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	_, text := requireAuthRequiredFrame(t, result)
	if !strings.Contains(text, "the Heimdallr sign-in was not accepted") || !strings.Contains(text, token.HeaderName) {
		t.Fatalf("frame text = %q, want the elicitation cause and the %s header", text, token.HeaderName)
	}
	if eid == "" {
		t.Fatal("the middleware elicited without an identifier")
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}
}

// TestSessionAuthMiddlewareTimeoutKeepsPendingForRetry verifies a sign-in that
// misses the elicitation wait keeps the pending authorization alive, reuses it
// on the next retry and lets the call run once the browser sign-in binds it.
func TestSessionAuthMiddlewareTimeoutKeepsPendingForRetry(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newTestServerSession(t, "session-timeout")
	var elicited []string
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(30*time.Millisecond),
		func(_ context.Context, _ *mcp.ServerSession, p *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			elicited = append(elicited, p.ElicitationID)
			return &mcp.ElicitResult{Action: elicitActionAccept}, nil
		})
	downstream := &recordingNext{result: successToolResult()}
	handler := middleware(downstream.handle)
	req := newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)

	result, err := handler(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	_, text := requireAuthRequiredFrame(t, result)
	if !strings.Contains(text, "has not finished yet") || !strings.Contains(text, token.HeaderName) {
		t.Fatalf("frame text = %q, want the pending sign-in guidance", text)
	}
	if len(elicited) != 1 {
		t.Fatalf("elicit calls = %d, want 1", len(elicited))
	}
	firstEID := elicited[0]
	if _, ok := manager.Pending(firstEID); !ok {
		t.Fatal("the pending authorization must stay valid until its TTL")
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}

	result, err = handler(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("second middleware() error = %v, want nil", err)
	}
	requireAuthRequiredFrame(t, result)
	if len(elicited) != 2 || elicited[1] != firstEID {
		t.Fatalf("retry elicited %v, want the reused identifier %q", elicited, firstEID)
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}

	if _, err := manager.Bind(firstEID, authsession.Credential{Token: "late-token", UserName: "alice"}); err != nil {
		t.Fatalf("Bind() error = %v", err)
	}

	result, err = handler(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("third middleware() error = %v, want nil", err)
	}
	if result != downstream.result {
		t.Fatalf("third middleware() result = %#v, want the downstream result", result)
	}
	if len(elicited) != 2 {
		t.Fatalf("elicit calls = %d, want 2", len(elicited))
	}
	if len(downstream.calls) != 1 {
		t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
	}
	got, ok := token.FromContext(downstream.calls[0].ctx)
	if !ok || got != "late-token" {
		t.Fatalf("downstream token = (%q, %t), want (\"late-token\", true)", got, ok)
	}
}

// TestSessionAuthMiddlewareObserveResultClearsCredential verifies a bound
// credential is dropped exactly when the downstream reports an invalid or an
// expired token, while the returned result or error stays untouched.
func TestSessionAuthMiddlewareObserveResultClearsCredential(t *testing.T) {
	cases := []struct {
		name    string
		respond func() (mcp.Result, error)
		clears  bool
	}{
		{
			name: "an invalid token frame",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrAuthTokenInvalid},
				}, nil
			},
			clears: true,
		},
		{
			name: "an expired token frame with a 64 bit code",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: int64(code.ErrAuthTokenExpired)},
				}, nil
			},
			clears: true,
		},
		{
			name: "an expired token frame with a floating code",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: float64(code.ErrAuthTokenExpired)},
				}, nil
			},
			clears: true,
		},
		{
			name: "an invalid token error",
			respond: func() (mcp.Result, error) {
				return nil, code.WithCode(code.ErrAuthTokenInvalid, "the upstream rejected the token")
			},
			clears: true,
		},
		{
			name: "an expired token wrapped error",
			respond: func() (mcp.Result, error) {
				return nil, code.WrapC(code.New("the token expired upstream"),
					code.ErrAuthTokenExpired, "the caller token expired")
			},
			clears: true,
		},
		{
			name: "an unrelated tool error frame",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrBackendUnavailable},
				}, nil
			},
		},
		{
			name: "a success frame that mentions the invalid code",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					Meta: mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrAuthTokenInvalid},
				}, nil
			},
		},
		{
			name: "an error frame without a code",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{IsError: true}, nil
			},
		},
		{
			name: "an error frame with a non numeric code",
			respond: func() (mcp.Result, error) {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: "140102"},
				}, nil
			},
		},
		{
			name: "an unrelated protocol error",
			respond: func() (mcp.Result, error) {
				return nil, code.WithCode(code.ErrBackendUnavailable, "the backend is down")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			bindSessionCredential(t, manager, "session-observe", "session-token")
			session := newTestServerSession(t, "session-observe")
			elicitCalls := 0
			middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
				func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
					elicitCalls++
					return &mcp.ElicitResult{Action: elicitActionAccept}, nil
				})

			var wantResult mcp.Result
			var wantErr error
			downstream := &recordingNext{
				handler: func(context.Context, string, mcp.Request) (mcp.Result, error) {
					wantResult, wantErr = tc.respond()
					return wantResult, wantErr
				},
			}

			result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
				newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
			if result != wantResult {
				t.Fatalf("middleware() result = %#v, want %#v", result, wantResult)
			}
			if (err == nil) != (wantErr == nil) || (wantErr != nil && err.Error() != wantErr.Error()) {
				t.Fatalf("middleware() error = %v, want %v", err, wantErr)
			}
			if elicitCalls != 0 {
				t.Fatalf("elicit calls = %d, want 0", elicitCalls)
			}
			if _, stillBound := manager.Credential("session-observe"); stillBound == tc.clears {
				t.Fatalf("credential bound = %t, want cleared = %t", stillBound, tc.clears)
			}
		})
	}
}

// TestSessionAuthMiddlewareReElicitsAfterCredentialCleared verifies a call
// rejected with an invalid token drops the bound credential so the next call
// starts a new elicitation.
func TestSessionAuthMiddlewareReElicitsAfterCredentialCleared(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	bindSessionCredential(t, manager, "session-reelicit", "stale-token")
	session := newTestServerSession(t, "session-reelicit")
	elicitCalls := 0
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
		func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			elicitCalls++
			return &mcp.ElicitResult{Action: "decline"}, nil
		})
	req := newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)

	rejected := &recordingNext{
		result: &mcp.CallToolResult{
			IsError: true,
			Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrAuthTokenInvalid},
		},
	}
	result, err := middleware(rejected.handle)(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("first middleware() error = %v, want nil", err)
	}
	if result != rejected.result {
		t.Fatalf("first middleware() result = %#v, want the downstream frame unchanged", result)
	}
	if _, ok := manager.Credential("session-reelicit"); ok {
		t.Fatal("the rejected credential must be cleared")
	}

	declined := &recordingNext{}
	result, err = middleware(declined.handle)(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("second middleware() error = %v, want nil", err)
	}
	_, text := requireAuthRequiredFrame(t, result)
	if !strings.Contains(text, `"decline"`) {
		t.Fatalf("frame text = %q, want the declined action", text)
	}
	if elicitCalls != 1 {
		t.Fatalf("elicit calls = %d, want 1", elicitCalls)
	}
	if len(declined.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(declined.calls))
	}
}

// TestSessionAuthMiddlewareNilManagerPassesThrough verifies a middleware built
// without a manager, the disabled configuration, changes nothing.
func TestSessionAuthMiddlewareNilManagerPassesThrough(t *testing.T) {
	middleware := NewSessionAuthMiddleware(nil, testAuthConfig(time.Second))
	session := newTestServerSession(t, "session-nil-manager")
	downstream := &recordingNext{result: successToolResult()}

	result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	if result != downstream.result {
		t.Fatalf("middleware() result = %#v, want the downstream result", result)
	}
	if len(downstream.calls) != 1 {
		t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
	}
	if _, found := token.FromContext(downstream.calls[0].ctx); found {
		t.Fatal("the disabled middleware must not inject a token")
	}
}

// TestInstallSessionAuthPrependsMiddleware verifies the installer puts the
// session middleware in front of the existing middlewares and ignores nil
// inputs.
func TestInstallSessionAuthPrependsMiddleware(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	config := genericserver.NewMCPServerConfig[Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()

	markerCalled := false
	marker := mcp.Middleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			markerCalled = true
			return next(ctx, method, req)
		}
	})
	config.ReceiveMiddlewares = []mcp.Middleware{marker}
	InstallSessionAuth(config, manager, testAuthConfig(time.Second))
	if len(config.ReceiveMiddlewares) != 2 {
		t.Fatalf("ReceiveMiddlewares length = %d, want 2", len(config.ReceiveMiddlewares))
	}

	// Compose the slice the way the SDK does: the first middleware is the
	// outermost one. A tool call without a session is refused by the session
	// middleware, so the marker behind it must never run.
	downstream := &recordingNext{}
	handler := downstream.handle
	for i := len(config.ReceiveMiddlewares) - 1; i >= 0; i-- {
		handler = config.ReceiveMiddlewares[i](handler)
	}
	session := newTestServerSession(t, "")
	result, err := handler(context.Background(), toolsCallMethod,
		newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("composed handler error = %v, want nil", err)
	}
	requireAuthRequiredFrame(t, result)
	if markerCalled {
		t.Fatal("the existing middleware ran before the session middleware")
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}

	InstallSessionAuth(config, nil, testAuthConfig(time.Second))
	if len(config.ReceiveMiddlewares) != 2 {
		t.Fatalf("InstallSessionAuth() with a nil manager changed the middlewares to %d", len(config.ReceiveMiddlewares))
	}
	InstallSessionAuth(nil, manager, testAuthConfig(time.Second))
}

// TestSessionAuthMiddlewareIsolatesSessions checks the credentials and the
// elicitation transactions of one session never affect another, and an
// explicit token never clears the bound credential of the session.
func TestSessionAuthMiddlewareIsolatesSessions(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	bindSessionCredential(t, manager, "session-a", "token-a")
	sessionA := newTestServerSession(t, "session-a")
	sessionB := newTestServerSession(t, "session-b")

	elicitCalls := 0
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
		func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			elicitCalls++
			return &mcp.ElicitResult{Action: "decline"}, nil
		})

	// Session B has no credential: the declined sign-in must refuse it
	// without touching the credential of session A.
	rejected := &recordingNext{result: successToolResult()}
	result, err := middleware(rejected.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionB, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("middleware() error = %v, want nil", err)
	}
	_, text := requireAuthRequiredFrame(t, result)
	if !strings.Contains(text, `"decline"`) || !strings.Contains(text, token.HeaderName) {
		t.Fatalf("frame text = %q, want the declined action and the %s header", text, token.HeaderName)
	}
	if elicitCalls != 1 {
		t.Fatalf("elicit calls = %d, want 1", elicitCalls)
	}
	if len(rejected.calls) != 0 {
		t.Fatalf("downstream calls for session-b = %d, want 0", len(rejected.calls))
	}
	if cred, ok := manager.Credential("session-a"); !ok || cred.Token != "token-a" {
		t.Fatalf("Credential(session-a) = (%+v, %t), want token-a untouched", cred, ok)
	}
	if _, ok := manager.Credential("session-b"); ok {
		t.Fatal("the declined sign-in must not bind a credential to session-b")
	}

	// The resource path behind the guard keeps refusing session B as well.
	guarded := &recordingNext{}
	handler := middleware(NewTokenGuard()(guarded.handle))
	if _, err := handler(context.Background(), resourcesReadMethod,
		newAuthResourceRead(sessionB, "heimdallr://agents", nil, nil)); !code.IsCode(err, code.ErrAuthTokenMissing) {
		t.Fatalf("resource read error = %v, want code %d", err, code.ErrAuthTokenMissing)
	}
	if len(guarded.calls) != 0 {
		t.Fatalf("downstream resource calls = %d, want 0", len(guarded.calls))
	}

	// An explicit token that the downstream rejects must not clear the
	// credential bound to the session, and the session credential must not
	// replace the explicit one.
	invalidFrame := &mcp.CallToolResult{
		IsError: true,
		Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrAuthTokenInvalid},
	}
	explicitRejected := &recordingNext{handler: func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return invalidFrame, nil
	}}
	header := http.Header{token.HeaderName: {"explicit-token"}}
	result, err = middleware(explicitRejected.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionA, mcpapiv1.ToolGroupGet, header, nil))
	if err != nil {
		t.Fatalf("explicit middleware() error = %v, want nil", err)
	}
	if result != invalidFrame {
		t.Fatalf("explicit middleware() result = %#v, want the downstream frame unchanged", result)
	}
	if len(explicitRejected.calls) != 1 {
		t.Fatalf("explicit downstream calls = %d, want 1", len(explicitRejected.calls))
	}
	explicitCall, ok := explicitRejected.calls[0].req.(*mcp.CallToolRequest)
	if !ok {
		t.Fatalf("explicit downstream request = %T, want a *mcp.CallToolRequest", explicitRejected.calls[0].req)
	}
	if got, ok := token.FromServerRequest(explicitCall); !ok || got != "explicit-token" {
		t.Fatalf("explicit downstream request token = (%q, %t), want (\"explicit-token\", true)", got, ok)
	}
	if _, found := token.FromContext(explicitRejected.calls[0].ctx); found {
		t.Fatal("the middleware must not inject the session credential when an explicit token is present")
	}
	if cred, ok := manager.Credential("session-a"); !ok || cred.Token != "token-a" {
		t.Fatalf("Credential(session-a) = (%+v, %t), the explicit token must not clear it", cred, ok)
	}

	// The next call without an explicit token still runs with the bound
	// credential and does not start a new elicitation.
	bound := &recordingNext{result: successToolResult()}
	result, err = middleware(bound.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionA, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("bound middleware() error = %v, want nil", err)
	}
	if result != bound.result {
		t.Fatalf("bound middleware() result = %#v, want the downstream result", result)
	}
	if got, ok := token.FromContext(bound.calls[0].ctx); !ok || got != "token-a" {
		t.Fatalf("bound downstream token = (%q, %t), want (\"token-a\", true)", got, ok)
	}
	if elicitCalls != 1 {
		t.Fatalf("elicit calls = %d, want 1", elicitCalls)
	}
}

// TestSessionAuthMiddlewareClearsOnlyTheRejectedSession checks a rejected
// credential clears the session it belongs to while the other sessions stay
// bound.
func TestSessionAuthMiddlewareClearsOnlyTheRejectedSession(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	bindSessionCredential(t, manager, "session-reject-a", "token-a")
	bindSessionCredential(t, manager, "session-reject-b", "token-b")
	sessionA := newTestServerSession(t, "session-reject-a")
	sessionB := newTestServerSession(t, "session-reject-b")

	elicitCalls := 0
	middleware := newSessionAuthMiddleware(manager, testAuthConfig(time.Second),
		func(context.Context, *mcp.ServerSession, *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			elicitCalls++
			return &mcp.ElicitResult{Action: "decline"}, nil
		})

	seenTokens := make([]string, 0, 2)
	downstream := &recordingNext{handler: func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
		value, _ := token.FromContext(ctx)
		seenTokens = append(seenTokens, value)
		if value == "token-a" {
			return &mcp.CallToolResult{
				IsError: true,
				Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: code.ErrAuthTokenInvalid},
			}, nil
		}
		return successToolResult(), nil
	}}
	handler := middleware(downstream.handle)

	result, err := handler(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionA, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("session A middleware() error = %v, want nil", err)
	}
	if frame, ok := result.(*mcp.CallToolResult); !ok || frame == nil || !frame.IsError {
		t.Fatalf("session A result = %#v, want the rejected error frame", result)
	}
	if _, ok := manager.Credential("session-reject-a"); ok {
		t.Fatal("the rejected credential of session A must be cleared")
	}
	if cred, ok := manager.Credential("session-reject-b"); !ok || cred.Token != "token-b" {
		t.Fatalf("Credential(session-reject-b) = (%+v, %t), want token-b untouched", cred, ok)
	}

	result, err = handler(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionB, mcpapiv1.ToolGroupGet, nil, nil))
	if err != nil {
		t.Fatalf("session B middleware() error = %v, want nil", err)
	}
	if frame, ok := result.(*mcp.CallToolResult); !ok || frame == nil || frame.IsError {
		t.Fatalf("session B result = %#v, want a successful call", result)
	}
	if len(seenTokens) != 2 || seenTokens[0] != "token-a" || seenTokens[1] != "token-b" {
		t.Fatalf("downstream tokens = %v, want [token-a token-b]", seenTokens)
	}
	if elicitCalls != 0 {
		t.Fatalf("elicit calls = %d, want 0", elicitCalls)
	}
	if cred, ok := manager.Credential("session-reject-b"); !ok || cred.Token != "token-b" {
		t.Fatalf("Credential(session-reject-b) = (%+v, %t), want token-b still bound", cred, ok)
	}
}
