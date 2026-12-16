// Package v1 is the middleware layer of the Heimdallr MCP service.
//
// A middleware wraps the service factory, so it sees every method of every
// domain without the transport layer knowing it exists. The run options name
// the middlewares to install; the assembly looks them up in the set this
// package publishes.
package v1

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"

	mcpmwv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/middleware/v1"
)

// Middleware wraps the service factory of the Heimdallr MCP service.
type Middleware = mcpmwv1.Middleware[svcv1.Factory]

// Middlewares returns the middlewares of the service, keyed by the name the
// run options use.
//
// The set is a value, not a registry: the assembly reads it once and nothing
// can mutate it afterwards, so the middlewares a deployment installs are the
// ones this file lists.
func Middlewares() mcpmwv1.Middlewares[svcv1.Factory] {
	return mcpmwv1.Middlewares[svcv1.Factory]{
		mcpapiv1.MiddlewareLogging: LoggingMiddleware(),
	}
}
