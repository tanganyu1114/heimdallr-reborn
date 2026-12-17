package v1

import (
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"

	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Install mounts the control flow of the transport layer on the server
// configuration.
//
// The credential of the caller travels in the request headers, so a credential
// is never a field of a wire type: the enricher lifts it out of the headers
// into the request context and the guard refuses a call that carries none. The
// encoder and the enhancer keep the failures and the freshness of the probe
// answers readable for the model.
//
// The installation lives here instead of the options package because the
// control flow is a decision of this layer: the options only hand over the
// values it needs (see options.ApplyTo). It must run before the configuration
// is completed, which reads these fields once.
func Install(
	c *genericserver.MCPServerConfig[Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory],
	serverName string,
) {
	c.RequestCtxEnrichers = []mcpcontrolv1.RequestCtxEnricher{NewTokenEnricher()}
	c.ToolErrorEncoder = NewToolErrorEncoder()
	c.ResultMetaEnhancers = []mcpcontrolv1.ResultMetaEnhancer{
		NewResultMetaEnhancer(serverName),
	}
	c.ReceiveMiddlewares = []mcp.Middleware{NewTokenGuard()}
}

// InstallSessionAuth prepends the session authentication middleware so it runs
// before the token guard and before the framework control-flow middleware.
//
// A session credential is injected into the request context with
// token.WithContext, so every layer below keeps reading the same carrier as an
// explicit caller token. The installation must run after Install and before
// the configuration is completed, which copies the middleware slice once.
func InstallSessionAuth(
	c *genericserver.MCPServerConfig[Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory],
	manager *authsession.Manager,
	cfg SessionAuthConfig,
) {
	if c == nil || manager == nil {
		return
	}
	c.ReceiveMiddlewares = append([]mcp.Middleware{NewSessionAuthMiddleware(manager, cfg)}, c.ReceiveMiddlewares...)
}
