// Package token carries the credential of the MCP caller through the layers of
// the service.
//
// The MCP process owns no credential of its own: it reads the token of the
// caller once per request, or receives the session credential the elicitation
// sign-in bound to the MCP session in memory, keeps it in the request context
// and hands it to the outbound SDK call. The token is never written into a
// tool schema, a log line, disk or the readable part of a cache key: only a
// short digest of it may appear in a key. When the elicitation sign-in is
// enabled, the only credential state the process keeps is the in-memory
// association between an MCP session and the token obtained through the
// authorization page; account passwords never reach the process.
package token

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// HeaderName is the dedicated request header the Heimdallr API server reads
	// the caller token from. The MCP entry reuses the same name, so a client
	// that already talks to the API server needs no extra configuration.
	HeaderName = "X-Token"

	// AuthorizationHeader is the standard header of the bearer form. It is
	// only read when HeaderName is absent.
	AuthorizationHeader = "Authorization"

	// BearerPrefix is the scheme prefix of AuthorizationHeader.
	BearerPrefix = "Bearer "

	// MetaKey is the protocol metadata key read as the last resort, for
	// clients that can set neither a header nor a bearer token.
	MetaKey = "heimdallr/token"

	// digestLength is the number of hexadecimal characters of the credential
	// digest kept in a cache key.
	digestLength = 16
)

// contextKey is the private context key of the credential. It is an unexported
// struct type so no other package can collide with it or read it by accident.
type contextKey struct{}

// WithContext returns a context carrying the caller credential. An empty token
// leaves the context untouched.
func WithContext(ctx context.Context, token string) context.Context {
	if token == "" {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, token)
}

// FromContext reports the credential carried by the context.
func FromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	value, ok := ctx.Value(contextKey{}).(string)
	if !ok || value == "" {
		return "", false
	}
	return value, true
}

// Require returns the credential of the caller or ErrAuthTokenMissing.
//
// The service layer calls it before every backend access: the transport layer
// already refuses a request without a credential, this is the defensive
// re-check of the layer that owns the error code.
//
// The reason travels as the cause of the coded error on purpose: the plain text
// of an error code is the fixed sentence of the error code document, so only
// the cause can say where the credential belongs.
func Require(ctx context.Context) (string, error) {
	value, ok := FromContext(ctx)
	if !ok {
		return "", code.WrapC(
			errors.Errorf("the request carries no Heimdallr token; send it in the %s header, as a bearer token or in the %q meta key",
				HeaderName, MetaKey),
			code.ErrAuthTokenMissing,
			"the request carries no Heimdallr caller credential")
	}
	return value, nil
}

// FromHeader extracts the credential from the HTTP headers of a request. The
// dedicated header wins over the bearer token.
func FromHeader(header http.Header) (string, bool) {
	if header == nil {
		return "", false
	}
	if value := strings.TrimSpace(header.Get(HeaderName)); value != "" {
		return value, true
	}
	authorization := strings.TrimSpace(header.Get(AuthorizationHeader))
	if len(authorization) <= len(BearerPrefix) ||
		!strings.EqualFold(authorization[:len(BearerPrefix)], BearerPrefix) {
		return "", false
	}
	value := strings.TrimSpace(authorization[len(BearerPrefix):])
	if value == "" {
		return "", false
	}
	return value, true
}

// FromServerRequest extracts the credential from an MCP request: the transport
// headers first, the protocol metadata last.
//
// The headers come from the Streamable HTTP transport, so req.Extra is only nil
// for a request assembled in process, a test for instance.
func FromServerRequest[P mcp.Params](req *mcp.ServerRequest[P]) (string, bool) {
	if req == nil {
		return "", false
	}
	if req.Extra != nil {
		if value, ok := FromHeader(req.Extra.Header); ok {
			return value, true
		}
	}
	if any(req.Params) == nil {
		return "", false
	}
	return fromMeta(req.Params.GetMeta())
}

// fromMeta reads the credential out of the protocol metadata map.
func fromMeta(meta map[string]any) (string, bool) {
	if len(meta) == 0 {
		return "", false
	}
	raw, ok := meta[MetaKey]
	if !ok {
		return "", false
	}
	value, ok := raw.(string)
	if !ok {
		return "", false
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	return value, true
}

// Fingerprint returns the short digest of a credential, usable as the identity
// part of a cache key. An empty credential gets the anonymous caller key of
// the probe cache. The plain token never reaches a cache key, a log line or
// an error message.
func Fingerprint(token string) string {
	if token == "" {
		return probe.AnonymousCaller
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])[:digestLength]
}

// WithSDKContext returns the context handed to the Heimdallr SDK client
// constructor. In pass through mode the SDK reads the credential back from it
// and writes it into the X-Token header of every outbound request.
func WithSDKContext(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, mwauthv1.RequestTokenKey, token)
}
