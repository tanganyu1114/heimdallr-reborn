package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// resourcesReadMethod is the only method the guard inspects. The SDK keeps its
// method table private, so the name is duplicated here.
const resourcesReadMethod = "resources/read"

// NewTokenEnricher extracts the credential of the caller before a tools/call
// is dispatched.
//
// The enricher never fails: a failure here would be turned into a JSON-RPC
// protocol error by the framework, which bypasses the tool error encoder and
// leaves the model without a documented error code. A missing credential is
// produced by the service layer instead, where it becomes a regular tool error
// frame with code ErrAuthTokenMissing.
//
// It also installs the meta holder the store fills with the provenance of a
// connectivity answer and the result enhancer publishes.
func NewTokenEnricher() mcpcontrolv1.RequestCtxEnricher {
	return func(ctx context.Context, req *mcp.CallToolRequest) (context.Context, error) {
		if mcpapiv1.MetaHolderFromContext(ctx) == nil {
			ctx = mcpapiv1.WithMetaHolder(ctx, mcpapiv1.NewMetaHolder())
		}
		callerToken, ok := token.FromServerRequest(req)
		if !ok {
			return ctx, nil
		}
		return token.WithContext(ctx, callerToken), nil
	}
}

// NewTokenGuard rejects a resources/read without a credential and carries the
// credential into the context of the ones that have it.
//
// The resource path has neither an enricher nor an error encoder, so a missing
// credential can only be refused as a protocol error here. Tools/call,
// initialize, the list methods and prompts/get pass through untouched: the
// list methods expose no inventory data and the prompt is static.
func NewTokenGuard() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method != resourcesReadMethod {
				return next(ctx, method, req)
			}
			readRequest, ok := req.(*mcp.ReadResourceRequest)
			if !ok {
				return next(ctx, method, req)
			}
			callerToken, found := token.FromServerRequest(readRequest)
			if !found {
				return nil, code.WithCode(code.ErrAuthTokenMissing,
					"the resource read carries no Heimdallr token; send it in the %s header or as a bearer token",
					token.HeaderName)
			}
			return next(token.WithContext(ctx, callerToken), method, req)
		}
	}
}
