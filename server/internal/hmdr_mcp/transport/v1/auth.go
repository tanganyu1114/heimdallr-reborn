package v1

import (
	"context"
	"fmt"
	"strings"
	"time"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// toolsCallMethod is the only method that may trigger the sign-in
	// elicitation. The SDK keeps its method table private, so the name is
	// duplicated here.
	toolsCallMethod = "tools/call"

	// elicitModeURL is the URL mode of the MCP elicitation request.
	elicitModeURL = "url"

	// elicitActionAccept is the user action that accepts an elicitation.
	elicitActionAccept = "accept"

	// elicitMessage is the sentence a client shows next to the sign-in link.
	elicitMessage = "Heimdallr sign-in is required before this tool can run. Open the authorization page to sign in."
)

// SessionAuthConfig carries the options of the session authentication
// middleware.
type SessionAuthConfig struct {
	// ElicitWait bounds how long a tools/call waits for the browser sign-in
	// after the client accepted the elicitation.
	ElicitWait time.Duration

	// AuthorizeURL builds the one-time authorization page URL of an
	// elicitation identifier.
	AuthorizeURL func(eid string) string
}

// elicitFunc sends one elicitation request to the client of a session. It is a
// seam so the flow can be exercised without a real client.
type elicitFunc func(ctx context.Context, session *mcp.ServerSession, params *mcp.ElicitParams) (*mcp.ElicitResult, error)

// sessionAuthMiddleware authenticates a tools/call through an elicitation URL
// sign-in when the request carries no explicit caller token and the session
// has no bound credential yet.
//
// The explicit token always wins: a request that carries the token header, a
// bearer token or the protocol meta key reaches the downstream layers
// untouched, so a client that already owns a token keeps the legacy behavior.
// A bound session credential is injected into the request context with
// token.WithContext, which is the same carrier the explicit token uses; every
// layer below (enricher, guard, service, store and SDK client) reads it without
// knowing where it came from.
//
// TODO(security): authenticate the elicitation link against phishing
// (origin allow list, signed state) before the sign-in page is exposed on a
// public deployment.
// TODO(affinity): the pending transactions and the session credentials live in
// the memory of this replica; a multi-replica deployment needs sticky routing
// by Mcp-Session-Id or a shared state store.
// TODO(notifications): subscribe to the elicitation completion notification
// once the SDK exposes it, instead of relying on the accepted result and the
// WaitCredential window.
// TODO(audit): emit structured audit events of the authorization outcome
// (session and user name only, never the token) and warn at startup when the
// API server runs with multipoint sign-in enabled.
type sessionAuthMiddleware struct {
	manager *authsession.Manager
	cfg     SessionAuthConfig
	elicit  elicitFunc
	encode  mcpcontrolv1.ToolErrorEncoder
}

// NewSessionAuthMiddleware builds the session authentication receiving
// middleware of the transport layer.
//
// A nil manager disables the middleware: every request passes through, which
// keeps the disabled configuration byte-for-byte identical to the legacy
// behavior.
func NewSessionAuthMiddleware(manager *authsession.Manager, cfg SessionAuthConfig) mcp.Middleware {
	return newSessionAuthMiddleware(manager, cfg, nil)
}

// newSessionAuthMiddleware builds the middleware with an optional elicitation
// sender. Tests inject a fake sender here to drive every branch without a
// client connection.
func newSessionAuthMiddleware(
	manager *authsession.Manager,
	cfg SessionAuthConfig,
	elicit elicitFunc,
) mcp.Middleware {
	if elicit == nil {
		elicit = func(ctx context.Context, session *mcp.ServerSession, params *mcp.ElicitParams) (*mcp.ElicitResult, error) {
			return session.Elicit(ctx, params)
		}
	}
	m := &sessionAuthMiddleware{
		manager: manager,
		cfg:     cfg,
		elicit:  elicit,
		encode:  NewToolErrorEncoder(),
	}
	return m.middleware
}

// middleware wraps the next handler with the session authentication flow.
func (m *sessionAuthMiddleware) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	if m.manager == nil {
		return next
	}
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		// An explicit token always wins over the session credential.
		if _, found := explicitTokenOf(req); found {
			return next(ctx, method, req)
		}

		sessionID := requestSessionID(req)
		callReq, isToolCall := req.(*mcp.CallToolRequest)
		if sessionID == "" {
			if method != toolsCallMethod {
				return next(ctx, method, req)
			}
			return m.authRequired(ctx, callReq, fmt.Errorf(
				"the request has no MCP session to bind the sign-in to; send the Heimdallr token in the %s header instead",
				token.HeaderName)), nil
		}

		if credential, bound := m.manager.Credential(sessionID); bound {
			result, err := next(token.WithContext(ctx, credential.Token), method, req)
			m.observeResult(sessionID, result, err)
			return result, err
		}

		// Only tools/call triggers the sign-in; every other method (including
		// resources/read) passes through to the token guard.
		if method != toolsCallMethod {
			return next(ctx, method, req)
		}
		if !isToolCall || callReq == nil {
			return next(ctx, method, req)
		}
		return m.handleToolCall(ctx, next, method, req, callReq, sessionID)
	}
}

// handleToolCall runs the URL elicitation flow of one tools/call that carries
// neither an explicit token nor a session credential.
func (m *sessionAuthMiddleware) handleToolCall(
	ctx context.Context,
	next mcp.MethodHandler,
	method string,
	req mcp.Request,
	callReq *mcp.CallToolRequest,
	sessionID string,
) (mcp.Result, error) {
	toolName := ""
	if callReq.Params != nil {
		toolName = callReq.Params.Name
	}

	pending, _ := m.manager.BeginAuthorization(sessionID, toolName)
	if pending.EID == "" {
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the sign-in transaction could not be started; retry the tool call or send the Heimdallr token in the %s header",
			token.HeaderName)), nil
	}

	authorizeURL := ""
	if m.cfg.AuthorizeURL != nil {
		authorizeURL = m.cfg.AuthorizeURL(pending.EID)
	}
	if strings.TrimSpace(authorizeURL) == "" {
		m.manager.CancelAuthorization(pending.EID)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the sign-in page is not configured; send the Heimdallr token in the %s header instead",
			token.HeaderName)), nil
	}

	serverSession, ok := req.GetSession().(*mcp.ServerSession)
	if !ok || serverSession == nil {
		m.manager.CancelAuthorization(pending.EID)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the request has no MCP server session to elicit the sign-in from; send the Heimdallr token in the %s header instead",
			token.HeaderName)), nil
	}

	elicitResult, err := m.elicit(ctx, serverSession, &mcp.ElicitParams{
		Mode:          elicitModeURL,
		URL:           authorizeURL,
		ElicitationID: pending.EID,
		Message:       elicitMessage,
	})
	if err != nil {
		m.manager.CancelAuthorization(pending.EID)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the client could not open the Heimdallr sign-in page: %v; send the Heimdallr token in the %s header instead",
			err, token.HeaderName)), nil
	}
	action := ""
	if elicitResult != nil {
		action = elicitResult.Action
	}
	if action != elicitActionAccept {
		m.manager.CancelAuthorization(pending.EID)
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the Heimdallr sign-in was not accepted (action %q); retry the tool call to start the sign-in again, or send the Heimdallr token in the %s header",
			action, token.HeaderName)), nil
	}

	credential, bound := m.manager.WaitCredential(ctx, sessionID, m.cfg.ElicitWait)
	if !bound {
		// The pending transaction stays valid until its TTL so a sign-in
		// completed in the browser after the wait can bind on the next retry.
		return m.authRequired(ctx, callReq, fmt.Errorf(
			"the Heimdallr sign-in has not finished yet; complete it in the browser and retry the tool call, or send the Heimdallr token in the %s header",
			token.HeaderName)), nil
	}

	result, err := next(token.WithContext(ctx, credential.Token), method, req)
	m.observeResult(sessionID, result, err)
	return result, err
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
	if err != nil && (code.IsCode(err, code.ErrAuthTokenInvalid) || code.IsCode(err, code.ErrAuthTokenExpired)) {
		m.manager.Clear(sessionID)
		return
	}
	callResult, ok := result.(*mcp.CallToolResult)
	if !ok || callResult == nil || !callResult.IsError {
		return
	}
	errorCode, ok := errorCodeOf(callResult.Meta)
	if !ok {
		return
	}
	if errorCode == code.ErrAuthTokenInvalid || errorCode == code.ErrAuthTokenExpired {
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
