package v1

import (
	"context"
	"fmt"
	"strings"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	logV1 "github.com/ClessLi/component-base/pkg/log/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// toolsCallMethod is the only method that may trigger the sign-in
	// elicitation. The SDK keeps its method table private, so the name is
	// duplicated here.
	toolsCallMethod = "tools/call"

	// elicitModeURL is the URL mode of the MCP elicitation request.
	elicitModeURL = "url"

	// elicitMessage is the sentence a client shows next to the sign-in link.
	elicitMessage = "Heimdallr sign-in is required before this tool can run. Open the authorization page to sign in with an account or a personal API key."

	// protocolVersion20251125 is the MCP protocol version that defines the
	// URLElicitationRequiredError (-32042) and the URL elicitation capability.
	protocolVersion20251125 = "2025-11-25"

	// latestProtocolVersion mirrors the fallback protocol version the pinned
	// MCP go-sdk negotiates for an unsupported requested version.
	latestProtocolVersion = "2025-06-18"
)

// SessionAuthConfig carries the options of the session authentication
// middleware.
type SessionAuthConfig struct {
	// AuthorizeURL builds the one-time authorization page URL of an
	// elicitation identifier.
	AuthorizeURL func(eid string) string
}

// sessionAuthMiddleware authenticates a tools/call through an elicitation URL
// sign-in when the request carries no explicit caller token and the session
// has no bound credential yet.
//
// The sign-in happens on the authorization page with a Heimdallr account or a
// personal API key; the credential issued by the API server never travels back
// to the MCP client. A credential already attached to the request stays
// supported for compatibility with pre-authenticated deployments: it always
// wins and reaches the downstream layers untouched. A bound session credential
// is injected into the request context with token.WithContext, which is the
// same carrier the explicit token uses; every layer below (enricher, guard,
// service, store and SDK client) reads it without knowing where it came from.
//
// TODO(security): authenticate the elicitation link against phishing
// (origin allow list, signed state) before the sign-in page is exposed on a
// public deployment.
// TODO(affinity): the pending transactions and the session credentials live in
// the memory of this replica; a multi-replica deployment needs sticky routing
// by Mcp-Session-Id or a shared state store.
// TODO(notifications): the MCP 2025-11-25 specification marks
// notifications/elicitation/complete as optional (MAY); the pinned SDK exposes
// no public server API to send it. Send it best effort once such an API is
// available and keep the client retry as the fallback.
// TODO(audit): emit structured audit events of the authorization outcome
// (session and user name only, never the token) and warn at startup when the
// API server runs with multipoint sign-in enabled.
type sessionAuthMiddleware struct {
	manager *authsession.Manager
	cfg     SessionAuthConfig
	encode  mcpcontrolv1.ToolErrorEncoder
}

// NewSessionAuthMiddleware builds the session authentication receiving
// middleware of the transport layer.
//
// A nil manager disables the middleware: every request passes through, which
// keeps the disabled configuration byte-for-byte identical to the legacy
// behavior.
func NewSessionAuthMiddleware(manager *authsession.Manager, cfg SessionAuthConfig) mcp.Middleware {
	m := &sessionAuthMiddleware{
		manager: manager,
		cfg:     cfg,
		encode:  NewToolErrorEncoder(),
	}
	return m.middleware
}

// middleware wraps the next handler with the session authentication flow.
func (m *sessionAuthMiddleware) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	if m.manager == nil {
		logV1.Debug("session auth: disabled; no auth session manager configured")
		return next
	}
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		// An explicit token always wins over the session credential.
		if _, found := explicitTokenOf(req); found {
			logV1.Debugf("session auth: %q carries an explicit caller token; bypassing session authentication", method)
			return next(ctx, method, req)
		}

		sessionID := requestSessionID(req)
		callReq, isToolCall := req.(*mcp.CallToolRequest)
		if sessionID == "" {
			if method != toolsCallMethod {
				return next(ctx, method, req)
			}
			logV1.Info("session auth: tools/call rejected: the request has no MCP session to bind the sign-in to")
			return m.authRequired(ctx, callReq, fmt.Errorf(
				"the request has no MCP session to bind the sign-in to; retry the tool call over an initialized MCP session")), nil
		}

		if credential, bound := m.manager.Credential(sessionID); bound {
			logV1.Debugf("session auth: using the credential bound to session fingerprint %s for %q",
				fingerprintSession(sessionID), method)
			result, err := next(token.WithContext(ctx, credential.Token), method, req)
			m.observeResult(sessionID, result, err)
			return result, err
		}

		// Only tools/call triggers the sign-in; every other method (including
		// resources/read) passes through to the token guard.
		if method != toolsCallMethod {
			logV1.Debugf("session auth: session fingerprint %s has no bound credential; %q passed through", fingerprintSession(sessionID), method)
			return next(ctx, method, req)
		}
		if !isToolCall || callReq == nil {
			logV1.Warn("session auth: tools/call has an unexpected request shape; passing through without session authentication")
			return next(ctx, method, req)
		}
		return m.handleToolCall(ctx, req, callReq, sessionID)
	}
}

// handleToolCall delivers the authorization page URL of one tools/call that
// carries neither an explicit token nor a session credential. A session that
// negotiated MCP 2025-11-25 and declared the URL elicitation capability
// receives the official URLElicitationRequiredError (-32042); every other
// session receives the 140105 tool error frame carrying the same link.
func (m *sessionAuthMiddleware) handleToolCall(
	ctx context.Context,
	req mcp.Request,
	callReq *mcp.CallToolRequest,
	sessionID string,
) (mcp.Result, error) {
	toolName := ""
	if callReq.Params != nil {
		toolName = callReq.Params.Name
	}
	sessionFp := fingerprintSession(sessionID)

	pending, created := m.manager.BeginAuthorization(sessionID, toolName)
	if pending.EID == "" {
		logV1.Warnf("session auth: failed to start the sign-in transaction for session fingerprint %s (tool %q)", sessionFp, toolName)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the sign-in transaction could not be started; retry the tool call")), nil
	}

	authorizeURL := ""
	if m.cfg.AuthorizeURL != nil {
		authorizeURL = m.cfg.AuthorizeURL(pending.EID)
	}
	if strings.TrimSpace(authorizeURL) == "" {
		m.manager.CancelAuthorization(pending.EID)
		logV1.Warnf("session auth: authorization page URL is not configured; cannot start the sign-in for session fingerprint %s (tool %q)", sessionFp, toolName)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the Heimdallr authorization page is not configured; ask the Heimdallr MCP administrator to enable it")), nil
	}

	serverSession, _ := req.GetSession().(*mcp.ServerSession)
	if supportsURLElicitationRequiredError(serverSession) {
		logSignInRequired(created, sessionFp, toolName, "URLElicitationRequiredError")
		// The pending authorization stays valid until its TTL so the sign-in
		// completed in the browser binds to this session and a retry of the
		// same tool call succeeds. The error must stay unwrapped so the
		// JSON-RPC layer preserves its data.elicitations payload.
		return nil, mcp.URLElicitationRequiredError([]*mcp.ElicitParams{{
			Mode:          elicitModeURL,
			Message:       elicitMessage,
			URL:           authorizeURL,
			ElicitationID: pending.EID,
		}})
	}

	// Sessions that did not negotiate MCP 2025-11-25 with the URL elicitation
	// capability keep the 140105 tool error frame carrying the one-time link.
	// The pending authorization stays valid until its TTL as well.
	logSignInRequired(created, sessionFp, toolName, "the ErrAuthRequired tool error frame")
	return m.authRequired(ctx, callReq, fmt.Errorf(
		"the client did not negotiate MCP 2025-11-25 URL elicitation; open %s in a browser to sign in with an account or a personal API key and retry the tool call",
		authorizeURL)), nil
}

// logSignInRequired records the delivery of a sign-in link. Only the session
// that creates the pending authorization logs at info level; a retry that
// reuses the pending transaction stays at debug so a client retry loop cannot
// flood the log.
func logSignInRequired(created bool, sessionFp, toolName, response string) {
	if created {
		logV1.Infof("session auth: sign-in required for session fingerprint %s (tool %q); responding with %s", sessionFp, toolName, response)
		return
	}
	logV1.Debugf("session auth: reusing the pending sign-in for session fingerprint %s (tool %q); responding with %s", sessionFp, toolName, response)
}

// effectiveProtocolVersion normalizes the protocol version requested in the
// initialize handshake the same way the pinned MCP go-sdk negotiates it: a
// version outside the supported table negotiates to 2025-06-18.
func effectiveProtocolVersion(requested string) string {
	switch requested {
	case "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05":
		return requested
	default:
		return latestProtocolVersion
	}
}

// supportsURLElicitationRequiredError reports whether the session negotiated
// MCP 2025-11-25 and declared the URL elicitation capability. Only those
// sessions receive the official -32042 error; the version check compares the
// negotiated version exactly because 2026-07-28 removed -32042.
func supportsURLElicitationRequiredError(session *mcp.ServerSession) bool {
	if session == nil {
		return false
	}
	params := session.InitializeParams()
	if params == nil {
		return false
	}
	if effectiveProtocolVersion(params.ProtocolVersion) != protocolVersion20251125 {
		return false
	}
	caps := params.Capabilities
	return caps != nil && caps.Elicitation != nil && caps.Elicitation.URL != nil
}

// authRequired renders the ErrAuthRequired tool error frame of a short
// circuited call. The concrete reason travels as the cause of the coded error,
// where the error encoder publishes it in the readable content of the frame.
func (m *sessionAuthMiddleware) authRequired(
	ctx context.Context,
	req *mcp.CallToolRequest,
	cause error,
) *mcp.CallToolResult {
	coded := code.WrapC(cause, code.ErrAuthRequired, "the tool call requires a Heimdallr sign-in")
	encodeReq := req
	if encodeReq != nil && encodeReq.Params == nil {
		encodeReq = nil
	}
	if result := m.encode(ctx, encodeReq, coded); result != nil {
		return result
	}
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: coded.Error()}},
	}
}

// observeResult drops the session credential when the downstream layers reject
// it, so the next call asks the user to sign in again. The result handed back
// to the client is never changed here.
func (m *sessionAuthMiddleware) observeResult(sessionID string, result mcp.Result, err error) {
	sessionFp := fingerprintSession(sessionID)
	if err != nil {
		reason := ""
		switch {
		case code.IsCode(err, code.ErrAuthTokenInvalid):
			reason = "invalid"
		case code.IsCode(err, code.ErrAuthTokenExpired):
			reason = "expired"
		}
		if reason != "" {
			logV1.Warnf("session auth: downstream rejected the credential of session fingerprint %s (reason: %s): %v; clearing the session credential",
				sessionFp, reason, err)
			m.manager.Clear(sessionID)
			return
		}
	}
	callResult, ok := result.(*mcp.CallToolResult)
	if !ok || callResult == nil || !callResult.IsError {
		return
	}
	errorCode, ok := errorCodeOf(callResult.Meta)
	if !ok {
		return
	}
	reason := ""
	switch errorCode {
	case code.ErrAuthTokenInvalid:
		reason = "invalid"
	case code.ErrAuthTokenExpired:
		reason = "expired"
	}
	if reason != "" {
		logV1.Warnf("session auth: downstream tool result reported an %s credential (code %d) for session fingerprint %s; clearing the session credential",
			reason, errorCode, sessionFp)
		m.manager.Clear(sessionID)
	}
}

// explicitTokenOf extracts the explicit caller token of a request, the same
// way token.FromServerRequest does for the tool and resource paths.
func explicitTokenOf(req mcp.Request) (string, bool) {
	switch typed := req.(type) {
	case *mcp.CallToolRequest:
		if typed == nil || typed.Params == nil {
			return "", false
		}
		return token.FromServerRequest(typed)
	case *mcp.ReadResourceRequest:
		if typed == nil || typed.Params == nil {
			return "", false
		}
		return token.FromServerRequest(typed)
	default:
		return "", false
	}
}

// fingerprintSession returns the short non-reversible pseudonym of an MCP
// session for log lines. The full session identifier acts as the bearer
// handle of a bound credential, so it never appears in a log.
func fingerprintSession(sessionID string) string {
	return token.Fingerprint(sessionID)
}

// requestSessionID returns the MCP session identifier of a request, or the
// empty string when none is available.
func requestSessionID(req mcp.Request) string {
	if req == nil {
		return ""
	}
	session := req.GetSession()
	if session == nil {
		return ""
	}
	if serverSession, ok := session.(*mcp.ServerSession); ok && serverSession == nil {
		return ""
	}
	return session.ID()
}

// errorCodeOf reads the error code published in the _meta of a tool result.
func errorCodeOf(meta mcp.Meta) (int, bool) {
	if len(meta) == 0 {
		return 0, false
	}
	raw, ok := meta[mcpapiv1.MetaKeyErrorCode]
	if !ok {
		return 0, false
	}
	switch value := raw.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	default:
		return 0, false
	}
}
