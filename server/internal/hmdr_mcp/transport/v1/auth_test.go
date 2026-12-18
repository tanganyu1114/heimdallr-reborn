package v1

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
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
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// testAuthorizeURL builds the authorization URL of the middleware tests.
func testAuthorizeURL(eid string) string {
	return "https://mcp.example.com/mcp-auth/authorize?eid=" + url.QueryEscape(eid)
}

// testAuthConfig builds the middleware configuration of the tests.
func testAuthConfig() SessionAuthConfig {
	return SessionAuthConfig{AuthorizeURL: testAuthorizeURL}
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

// newTestServerSession connects a real server session over an in-memory pipe,
// completes the initialize handshake with the default client protocol version
// and reports the given session identifier.
func newTestServerSession(t *testing.T, id string) *mcp.ServerSession {
	t.Helper()

	return newInitializedServerSession(t, id, latestProtocolVersion, nil)
}

// newURLElicitationTestSession connects a real server session that negotiated
// MCP 2025-11-25 and declared the URL elicitation capability, the sessions that
// receive the official -32042 error.
func newURLElicitationTestSession(t *testing.T, id string) *mcp.ServerSession {
	t.Helper()

	return newInitializedServerSession(t, id, protocolVersion20251125, &mcp.ClientCapabilities{
		Elicitation: &mcp.ElicitationCapabilities{
			Form: &mcp.FormElicitationCapabilities{},
			URL:  &mcp.URLElicitationCapabilities{},
		},
	})
}

// newInitializedServerSession connects a real server session over a net.Pipe
// and performs the initialize handshake with the given client protocol version
// and capabilities, so InitializeParams() reflects a real negotiation.
func newInitializedServerSession(
	t *testing.T,
	id string,
	protocolVersion string,
	capabilities *mcp.ClientCapabilities,
) *mcp.ServerSession {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "session-auth-test", Version: "test"}, nil)
	clientConn, serverConn := net.Pipe()
	transport := fixedSessionTransport{
		inner: &mcp.IOTransport{Reader: serverConn, Writer: serverConn},
		id:    id,
	}
	session, err := server.Connect(context.Background(), transport, nil)
	if err != nil {
		_ = clientConn.Close()
		_ = serverConn.Close()
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Logf("session.Close() error = %v", err)
		}
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	if got := session.ID(); got != id {
		t.Fatalf("session.ID() = %q, want %q", got, id)
	}

	initialize := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    capabilities,
			"clientInfo":      map[string]any{"name": "session-auth-test-client", "version": "test"},
		},
	}
	request, err := json.Marshal(initialize)
	if err != nil {
		t.Fatalf("json.Marshal(initialize) error = %v", err)
	}
	request = append(request, '\n')

	if err := clientConn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("SetDeadline() error = %v", err)
	}
	if _, err := clientConn.Write(request); err != nil {
		t.Fatalf("write initialize request error = %v", err)
	}
	reader := bufio.NewReader(clientConn)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("read initialize response error = %v (partial %q)", err, line)
		}
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Error  *struct {
				Code    int64  `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(line, &message); err != nil {
			t.Fatalf("unmarshal initialize response %q error = %v", line, err)
		}
		if message.Method != "" || string(message.ID) != "1" {
			continue
		}
		if message.Error != nil {
			t.Fatalf("initialize failed: code=%d message=%q", message.Error.Code, message.Error.Message)
		}
		break
	}

	params := session.InitializeParams()
	if params == nil {
		t.Fatal("InitializeParams() = nil after the initialize handshake")
	}
	if params.ProtocolVersion != protocolVersion {
		t.Fatalf("InitializeParams().ProtocolVersion = %q, want %q", params.ProtocolVersion, protocolVersion)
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

// requireURLElicitationRequiredError asserts the call failed with the official,
// unwrapped URLElicitationRequiredError (-32042) carrying exactly one URL-mode
// elicitation and returns its identifier and URL.
func requireURLElicitationRequiredError(t *testing.T, result mcp.Result, err error) (string, string) {
	t.Helper()
	if result != nil {
		t.Fatalf("result = %#v, want nil alongside the JSON-RPC error", result)
	}
	rpcErr, ok := err.(*jsonrpc.Error)
	if !ok {
		t.Fatalf("error = %T (%v), want an unwrapped *jsonrpc.Error", err, err)
	}
	if rpcErr.Code != mcp.CodeURLElicitationRequired {
		t.Fatalf("error code = %d, want %d", rpcErr.Code, mcp.CodeURLElicitationRequired)
	}
	if rpcErr.Message != "URL elicitation required" {
		t.Fatalf("error message = %q, want %q", rpcErr.Message, "URL elicitation required")
	}

	var payload struct {
		Elicitations []json.RawMessage `json:"elicitations"`
	}
	if err := json.Unmarshal(rpcErr.Data, &payload); err != nil {
		t.Fatalf("unmarshal error data %q error = %v", rpcErr.Data, err)
	}
	if len(payload.Elicitations) != 1 {
		t.Fatalf("elicitations count = %d, want 1", len(payload.Elicitations))
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload.Elicitations[0], &fields); err != nil {
		t.Fatalf("unmarshal elicitation %q error = %v", payload.Elicitations[0], err)
	}
	if len(fields) != 4 {
		t.Fatalf("elicitation fields = %v, want only mode, message, url and elicitationId", fields)
	}
	if _, ok := fields["requestedSchema"]; ok {
		t.Fatalf("elicitation = %s, want no requestedSchema", payload.Elicitations[0])
	}
	var elicit struct {
		Mode          string `json:"mode"`
		Message       string `json:"message"`
		URL           string `json:"url"`
		ElicitationID string `json:"elicitationId"`
	}
	if err := json.Unmarshal(payload.Elicitations[0], &elicit); err != nil {
		t.Fatalf("unmarshal elicitation fields %q error = %v", payload.Elicitations[0], err)
	}
	if elicit.Mode != elicitModeURL {
		t.Fatalf("elicitation mode = %q, want %q", elicit.Mode, elicitModeURL)
	}
	if elicit.Message != elicitMessage {
		t.Fatalf("elicitation message = %q, want %q", elicit.Message, elicitMessage)
	}
	if elicit.ElicitationID == "" {
		t.Fatal("the elicitation carries no identifier")
	}
	if want := testAuthorizeURL(elicit.ElicitationID); elicit.URL != want {
		t.Fatalf("elicitation url = %q, want %q", elicit.URL, want)
	}
	return elicit.ElicitationID, elicit.URL
}

// TestSessionAuthMiddlewareExplicitTokenWins checks an explicit caller token
// reaches the downstream layers untouched and never starts a sign-in, even
// when the session already carries a bound credential.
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

			middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
			downstream := &recordingNext{result: successToolResult()}

			result, err := middleware(downstream.handle)(context.Background(), method, req)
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
				t.Fatal("the middleware must not inject the session credential when an explicit token is present")
			}
		})
	}
}

// TestSessionAuthMiddlewareInjectsBoundCredential checks a request without an
// explicit token runs with the bound credential in its context.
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

			middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
			downstream := &recordingNext{result: successToolResult()}

			result, err := middleware(downstream.handle)(context.Background(), tc.method, req)
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			if result != downstream.result {
				t.Fatalf("middleware() result = %#v, want the downstream result", result)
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

		auth := NewSessionAuthMiddleware(manager, testAuthConfig())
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

		auth := NewSessionAuthMiddleware(manager, testAuthConfig())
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

		auth := NewSessionAuthMiddleware(manager, testAuthConfig())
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
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
			newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, "no MCP session") || !strings.Contains(text, "retry the tool call") {
			t.Fatalf("frame text = %q, want the session guidance and the retry hint", text)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("tool call with a nil session", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
			newAuthToolCall(nil, mcpapiv1.ToolGroupGet, nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, "no MCP session") || !strings.Contains(text, "retry the tool call") {
			t.Fatalf("frame text = %q, want the session guidance and the retry hint", text)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("nil request tool call", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, nil)
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		if !strings.Contains(text, "no MCP session") || !strings.Contains(text, "retry the tool call") {
			t.Fatalf("frame text = %q, want the session guidance and the retry hint", text)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("other method without a session", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newTestServerSession(t, "")
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		result, err := middleware(downstream.handle)(context.Background(), resourcesReadMethod,
			newAuthResourceRead(session, "heimdallr://agents", nil, nil))
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		if result == nil || len(downstream.calls) != 1 {
			t.Fatalf("middleware() result = %#v with %d downstream calls, want a pass through", result, len(downstream.calls))
		}
		if _, found := token.FromContext(downstream.calls[0].ctx); found {
			t.Fatal("the middleware must not inject a token for a session without a credential")
		}
	})

	t.Run("nil request other method", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		if _, err := middleware(downstream.handle)(context.Background(), "initialize", nil); err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		if len(downstream.calls) != 1 {
			t.Fatalf("downstream calls = %d, want 1", len(downstream.calls))
		}
	})
}

// TestSessionAuthMiddlewareURLElicitationRequiredError checks a session that
// negotiated MCP 2025-11-25 and declared the URL elicitation capability receives
// the official URLElicitationRequiredError (-32042) carrying the one-time
// authorization link, while the pending authorization stays valid for the
// browser sign-in.
func TestSessionAuthMiddlewareURLElicitationRequiredError(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newURLElicitationTestSession(t, "session-elicits")
	middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
	downstream := &recordingNext{result: successToolResult()}

	result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
	eid, _ := requireURLElicitationRequiredError(t, result, err)

	pending, ok := manager.Pending(eid)
	if !ok {
		t.Fatal("the pending authorization must stay valid while the browser sign-in completes")
	}
	if pending.SessionID != "session-elicits" {
		t.Fatalf("pending.SessionID = %q, want %q", pending.SessionID, "session-elicits")
	}
	if pending.ToolName != mcpapiv1.ToolGroupGet {
		t.Fatalf("pending.ToolName = %q, want %q", pending.ToolName, mcpapiv1.ToolGroupGet)
	}
	if _, bound := manager.Credential("session-elicits"); bound {
		t.Fatal("no credential may be bound before the browser sign-in completes")
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}
}

// TestSessionAuthMiddlewareReusesPendingAndRunsAfterBind verifies a retry
// before the browser sign-in reuses the pending transaction and its identifier
// and URL, and once the sign-in binds the credential the same session retry
// runs the tool with the bound token.
func TestSessionAuthMiddlewareReusesPendingAndRunsAfterBind(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	session := newURLElicitationTestSession(t, "session-reuse")
	middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
	downstream := &recordingNext{result: successToolResult()}
	handler := middleware(downstream.handle)
	req := newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)

	firstResult, firstErr := handler(context.Background(), toolsCallMethod, req)
	firstEID, firstURL := requireURLElicitationRequiredError(t, firstResult, firstErr)

	secondResult, secondErr := handler(context.Background(), toolsCallMethod, req)
	secondEID, secondURL := requireURLElicitationRequiredError(t, secondResult, secondErr)
	if secondEID != firstEID || secondURL != firstURL {
		t.Fatalf("retry elicitation = (%q, %q), want the reused (%q, %q)", secondEID, secondURL, firstEID, firstURL)
	}
	if _, ok := manager.Pending(firstEID); !ok {
		t.Fatal("the pending authorization must stay valid until its TTL")
	}
	if len(downstream.calls) != 0 {
		t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
	}

	boundSessionID, bindErr := manager.Bind(firstEID, authsession.Credential{Token: "bound-token", UserName: "alice"})
	if bindErr != nil {
		t.Fatalf("Bind() error = %v", bindErr)
	}
	if boundSessionID != "session-reuse" {
		t.Fatalf("Bind() session = %q, want %q", boundSessionID, "session-reuse")
	}
	if _, ok := manager.Pending(firstEID); ok {
		t.Fatal("the pending authorization must be consumed by the bind")
	}

	result, err := handler(context.Background(), toolsCallMethod, req)
	if err != nil {
		t.Fatalf("third middleware() error = %v, want nil", err)
	}
	if result != downstream.result {
		t.Fatalf("third middleware() result = %#v, want the downstream result", result)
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

// TestSessionAuthMiddlewareFallbackToAuthRequiredFrame checks every session
// that did not negotiate MCP 2025-11-25 with the URL elicitation capability
// keeps the 140105 ErrAuthRequired tool error frame carrying the authorization
// link and keeps its pending authorization valid for the sign-in retry.
func TestSessionAuthMiddlewareFallbackToAuthRequiredFrame(t *testing.T) {
	urlCapabilities := func(form bool) *mcp.ClientCapabilities {
		caps := &mcp.ClientCapabilities{
			Elicitation: &mcp.ElicitationCapabilities{
				URL: &mcp.URLElicitationCapabilities{},
			},
		}
		if form {
			caps.Elicitation.Form = &mcp.FormElicitationCapabilities{}
		}
		return caps
	}

	cases := []struct {
		name            string
		protocolVersion string
		capabilities    *mcp.ClientCapabilities
	}{
		{
			name:            "2025-06-18 with the url capability",
			protocolVersion: "2025-06-18",
			capabilities:    urlCapabilities(true),
		},
		{
			name:            "2025-03-26 with the url capability",
			protocolVersion: "2025-03-26",
			capabilities:    urlCapabilities(true),
		},
		{
			name:            "2024-11-05 with the url capability",
			protocolVersion: "2024-11-05",
			capabilities:    urlCapabilities(true),
		},
		{
			name:            "an unknown newer version falls back to 2025-06-18",
			protocolVersion: "2026-07-28",
			capabilities:    urlCapabilities(true),
		},
		{
			name:            "2025-11-25 without capabilities",
			protocolVersion: protocolVersion20251125,
			capabilities:    nil,
		},
		{
			name:            "2025-11-25 with empty capabilities",
			protocolVersion: protocolVersion20251125,
			capabilities:    &mcp.ClientCapabilities{},
		},
		{
			name:            "2025-11-25 with an empty elicitation object",
			protocolVersion: protocolVersion20251125,
			capabilities: &mcp.ClientCapabilities{
				Elicitation: &mcp.ElicitationCapabilities{},
			},
		},
		{
			name:            "2025-11-25 with a form only elicitation capability",
			protocolVersion: protocolVersion20251125,
			capabilities: &mcp.ClientCapabilities{
				Elicitation: &mcp.ElicitationCapabilities{
					Form: &mcp.FormElicitationCapabilities{},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := authsession.NewManager(authsession.Settings{})
			const sessionID = "session-fallback"
			session := newInitializedServerSession(t, sessionID, tc.protocolVersion, tc.capabilities)
			middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
			downstream := &recordingNext{result: successToolResult()}

			result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
				newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			_, text := requireAuthRequiredFrame(t, result)
			existing, created := manager.BeginAuthorization(sessionID, mcpapiv1.ToolGroupGet)
			if created {
				t.Fatal("the fallback must keep the pending authorization of the tool call")
			}
			if existing.EID == "" {
				t.Fatal("the pending authorization carries no identifier")
			}
			if existing.SessionID != sessionID {
				t.Fatalf("pending.SessionID = %q, want %q", existing.SessionID, sessionID)
			}
			if !strings.Contains(text, testAuthorizeURL(existing.EID)) {
				t.Fatalf("frame text = %q, want it to contain the authorization URL %q", text, testAuthorizeURL(existing.EID))
			}
			if !strings.Contains(text, "2025-11-25") || !strings.Contains(text, "personal API key") {
				t.Fatalf("frame text = %q, want the protocol version and the personal API key guidance", text)
			}
			if len(downstream.calls) != 0 {
				t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
			}
			if _, bound := manager.Credential(sessionID); bound {
				t.Fatal("the fallback must not bind a credential")
			}
		})
	}
}

// TestSessionAuthMiddlewareWithoutAuthorizeURL verifies a missing authorize URL
// cancels the pending authorization and answers with the ErrAuthRequired frame
// even for a session that would receive the URLElicitationRequiredError.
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
			session := newURLElicitationTestSession(t, "session-unconfigured")
			middleware := NewSessionAuthMiddleware(manager, SessionAuthConfig{AuthorizeURL: tc.authorizeURL})
			downstream := &recordingNext{}

			result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod,
				newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil))
			if err != nil {
				t.Fatalf("middleware() error = %v, want nil", err)
			}
			_, text := requireAuthRequiredFrame(t, result)
			if !strings.Contains(text, "not configured") || !strings.Contains(text, "administrator") {
				t.Fatalf("frame text = %q, want the missing page guidance", text)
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
// tool call without parameters renders the documented delivery without
// panicking: the 140105 frame for the fallback sessions and the -32042 error
// for the URL elicitation sessions.
func TestSessionAuthMiddlewareHandlesToolCallWithoutParams(t *testing.T) {
	t.Run("fallback session renders the error frame", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newTestServerSession(t, "session-no-params")
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		req := &mcp.CallToolRequest{Session: session}
		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, req)
		if err != nil {
			t.Fatalf("middleware() error = %v, want nil", err)
		}
		_, text := requireAuthRequiredFrame(t, result)
		existing, created := manager.BeginAuthorization("session-no-params", "")
		if created {
			t.Fatal("the fallback must keep the pending authorization of the tool call")
		}
		if !strings.Contains(text, testAuthorizeURL(existing.EID)) || !strings.Contains(text, "retry the tool call") {
			t.Fatalf("frame text = %q, want the authorization link and the retry guidance", text)
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})

	t.Run("URL elicitation session receives the error", func(t *testing.T) {
		manager := authsession.NewManager(authsession.Settings{})
		session := newURLElicitationTestSession(t, "session-no-params-url")
		middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
		downstream := &recordingNext{}

		req := &mcp.CallToolRequest{Session: session}
		result, err := middleware(downstream.handle)(context.Background(), toolsCallMethod, req)
		eid, _ := requireURLElicitationRequiredError(t, result, err)
		pending, ok := manager.Pending(eid)
		if !ok {
			t.Fatal("the pending authorization must stay valid")
		}
		if pending.ToolName != "" {
			t.Fatalf("pending.ToolName = %q, want the empty tool name of a params-less call", pending.ToolName)
		}
		if pending.SessionID != "session-no-params-url" {
			t.Fatalf("pending.SessionID = %q, want %q", pending.SessionID, "session-no-params-url")
		}
		if len(downstream.calls) != 0 {
			t.Fatalf("downstream calls = %d, want 0", len(downstream.calls))
		}
	})
}

// TestEffectiveProtocolVersion checks the requested protocol versions are
// normalized the same way the pinned MCP go-sdk negotiates them.
func TestEffectiveProtocolVersion(t *testing.T) {
	cases := []struct {
		requested string
		want      string
	}{
		{requested: "2025-11-25", want: "2025-11-25"},
		{requested: "2025-06-18", want: "2025-06-18"},
		{requested: "2025-03-26", want: "2025-03-26"},
		{requested: "2024-11-05", want: "2024-11-05"},
		{requested: "2026-07-28", want: latestProtocolVersion},
		{requested: "", want: latestProtocolVersion},
	}

	for _, tc := range cases {
		if got := effectiveProtocolVersion(tc.requested); got != tc.want {
			t.Fatalf("effectiveProtocolVersion(%q) = %q, want %q", tc.requested, got, tc.want)
		}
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
			middleware := NewSessionAuthMiddleware(manager, testAuthConfig())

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
			if _, stillBound := manager.Credential("session-observe"); stillBound == tc.clears {
				t.Fatalf("credential bound = %t, want cleared = %t", stillBound, tc.clears)
			}
		})
	}
}

// TestSessionAuthMiddlewareReElicitsAfterCredentialCleared verifies a call
// rejected with an invalid or an expired token drops the bound credential so
// the next call starts a fresh URLElicitationRequiredError with a new
// identifier.
func TestSessionAuthMiddlewareReElicitsAfterCredentialCleared(t *testing.T) {
	cases := []struct {
		name      string
		errorCode int
	}{
		{name: "invalid token", errorCode: code.ErrAuthTokenInvalid},
		{name: "expired token", errorCode: code.ErrAuthTokenExpired},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const sessionID = "session-reelicit"
			manager := authsession.NewManager(authsession.Settings{})
			bindSessionCredential(t, manager, sessionID, "stale-token")
			session := newURLElicitationTestSession(t, sessionID)
			middleware := NewSessionAuthMiddleware(manager, testAuthConfig())
			req := newAuthToolCall(session, mcpapiv1.ToolGroupGet, nil, nil)
			rejectedFrame := func() *mcp.CallToolResult {
				return &mcp.CallToolResult{
					IsError: true,
					Meta:    mcp.Meta{mcpapiv1.MetaKeyErrorCode: tc.errorCode},
				}
			}

			firstRejected := &recordingNext{result: rejectedFrame()}
			result, err := middleware(firstRejected.handle)(context.Background(), toolsCallMethod, req)
			if err != nil {
				t.Fatalf("first middleware() error = %v, want nil", err)
			}
			if result != firstRejected.result {
				t.Fatalf("first middleware() result = %#v, want the downstream frame unchanged", result)
			}
			if len(firstRejected.calls) != 1 {
				t.Fatalf("first downstream calls = %d, want 1", len(firstRejected.calls))
			}
			if _, ok := manager.Credential(sessionID); ok {
				t.Fatal("the rejected credential must be cleared")
			}

			downstream := &recordingNext{}
			handler := middleware(downstream.handle)
			result, err = handler(context.Background(), toolsCallMethod, req)
			firstEID, _ := requireURLElicitationRequiredError(t, result, err)
			if _, ok := manager.Pending(firstEID); !ok {
				t.Fatal("the fresh pending authorization must stay valid")
			}
			if len(downstream.calls) != 0 {
				t.Fatalf("downstream calls after the clear = %d, want 0", len(downstream.calls))
			}

			if _, err := manager.Bind(firstEID, authsession.Credential{Token: "fresh-token", UserName: "alice"}); err != nil {
				t.Fatalf("Bind() error = %v", err)
			}

			secondRejected := &recordingNext{result: rejectedFrame()}
			result, err = middleware(secondRejected.handle)(context.Background(), toolsCallMethod, req)
			if err != nil {
				t.Fatalf("second middleware() error = %v, want nil", err)
			}
			if result != secondRejected.result {
				t.Fatalf("second middleware() result = %#v, want the downstream frame unchanged", result)
			}
			if len(secondRejected.calls) != 1 {
				t.Fatalf("second downstream calls = %d, want 1", len(secondRejected.calls))
			}
			if _, ok := manager.Credential(sessionID); ok {
				t.Fatal("the rejected fresh credential must be cleared")
			}

			result, err = handler(context.Background(), toolsCallMethod, req)
			secondEID, _ := requireURLElicitationRequiredError(t, result, err)
			if secondEID == firstEID {
				t.Fatalf("second elicitation identifier = %q, want a fresh one", secondEID)
			}
			if _, ok := manager.Pending(firstEID); ok {
				t.Fatalf("the consumed pending %q must not be revived", firstEID)
			}
			pending, ok := manager.Pending(secondEID)
			if !ok {
				t.Fatal("the fresh pending authorization must stay valid")
			}
			if pending.SessionID != sessionID {
				t.Fatalf("pending.SessionID = %q, want %q", pending.SessionID, sessionID)
			}
			if len(downstream.calls) != 0 {
				t.Fatalf("downstream calls before the fresh bind = %d, want 0", len(downstream.calls))
			}
		})
	}
}

// TestSessionAuthMiddlewareNilManagerPassesThrough verifies a middleware built
// without a manager, the disabled configuration, changes nothing.
func TestSessionAuthMiddlewareNilManagerPassesThrough(t *testing.T) {
	middleware := NewSessionAuthMiddleware(nil, testAuthConfig())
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
	InstallSessionAuth(config, manager, testAuthConfig())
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

	InstallSessionAuth(config, nil, testAuthConfig())
	if len(config.ReceiveMiddlewares) != 2 {
		t.Fatalf("InstallSessionAuth() with a nil manager changed the middlewares to %d", len(config.ReceiveMiddlewares))
	}
	InstallSessionAuth(nil, manager, testAuthConfig())
}

// TestSessionAuthMiddlewareIsolatesSessions checks the credentials and the
// sign-in transactions of one session never affect another, and an explicit
// token never clears the bound credential of the session.
func TestSessionAuthMiddlewareIsolatesSessions(t *testing.T) {
	manager := authsession.NewManager(authsession.Settings{})
	bindSessionCredential(t, manager, "session-a", "token-a")
	sessionA := newTestServerSession(t, "session-a")
	sessionB := newURLElicitationTestSession(t, "session-b")

	middleware := NewSessionAuthMiddleware(manager, testAuthConfig())

	// Session B has no credential: it receives the -32042 error pointing at
	// its own sign-in without touching the credential of session A.
	rejected := &recordingNext{result: successToolResult()}
	result, err := middleware(rejected.handle)(context.Background(), toolsCallMethod,
		newAuthToolCall(sessionB, mcpapiv1.ToolGroupGet, nil, nil))
	sessionBEID, _ := requireURLElicitationRequiredError(t, result, err)
	pendingB, ok := manager.Pending(sessionBEID)
	if !ok {
		t.Fatal("the pending authorization of session B must stay valid")
	}
	if pendingB.SessionID != "session-b" {
		t.Fatalf("pending.SessionID = %q, want %q", pendingB.SessionID, "session-b")
	}
	if len(rejected.calls) != 0 {
		t.Fatalf("downstream calls for session-b = %d, want 0", len(rejected.calls))
	}
	if cred, ok := manager.Credential("session-a"); !ok || cred.Token != "token-a" {
		t.Fatalf("Credential(session-a) = (%+v, %t), want token-a untouched", cred, ok)
	}
	if _, ok := manager.Credential("session-b"); ok {
		t.Fatal("the pending sign-in must not bind a credential to session-b")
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
	// credential and does not start a new sign-in.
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
	if pending, ok := manager.Pending(sessionBEID); !ok || pending.SessionID != "session-b" {
		t.Fatalf("Pending(%q) = (%+v, %t), want the untouched session-b pending", sessionBEID, pending, ok)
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

	middleware := NewSessionAuthMiddleware(manager, testAuthConfig())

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
	if cred, ok := manager.Credential("session-reject-b"); !ok || cred.Token != "token-b" {
		t.Fatalf("Credential(session-reject-b) = (%+v, %t), want token-b still bound", cred, ok)
	}
}
