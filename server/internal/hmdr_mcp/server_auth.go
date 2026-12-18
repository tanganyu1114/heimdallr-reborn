package hmdrmcp

import (
	"errors"
	"sync"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authpage"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/options"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
)

// sessionAuth bundles the process memory state of the elicitation sign-in with
// the authorization page and the login proxy client built for it.
//
// The hooks own its lifecycle: when the server shuts down the in-memory
// authorizations and credentials are dropped and the idle connections of the
// proxy client are released. A nil sessionAuth means the feature is disabled;
// every method is safe to call on it.
type sessionAuth struct {
	// manager owns the pending authorizations and the session credentials.
	manager *authsession.Manager

	// page serves the authorization page and the whitelisted login proxy.
	page *authpage.Handler

	// closeOnce guards the release because the framework may reach the
	// shutdown from more than one cleanup path.
	closeOnce sync.Once
}

// newSessionAuth builds the session authentication from the completed auth and
// client configuration and mounts it on the server configuration.
//
// It must run after ApplyTo (the transport control flow is already installed)
// and before MCPServerConfig.Complete, which copies the extra route and
// receive middleware slices once. The proxy client is a separate instance of
// the downstream client configuration: it shares the timeout and the static
// headers of the store client, but this module owns and releases it on
// shutdown.
func newSessionAuth(
	c *genericserver.MCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory],
	authCC *options.AuthConfig,
	clientCC *options.ClientConfig,
) (*sessionAuth, error) {
	if c == nil {
		return nil, errors.New("the MCP server configuration must not be nil")
	}
	if authCC == nil {
		return nil, errors.New("the resolved auth configuration must not be nil")
	}
	if clientCC == nil {
		return nil, errors.New("the resolved client configuration must not be nil")
	}

	manager := authsession.NewManager(authsession.Settings{
		PendingTTL:  authCC.PendingTTL,
		SessionTTL:  authCC.SessionTTL,
		MaxPending:  authCC.MaxPending,
		MaxSessions: authCC.MaxSessions,
	})

	proxyClient, err := clientCC.NewClient()
	if err != nil {
		return nil, err
	}
	page, err := authpage.New(manager, authpage.Config{
		APIBaseURL:    clientCC.BaseURL,
		PublicBaseURL: authCC.PublicBaseURL,
		PathPrefix:    authCC.PathPrefix,
		Embed: authpage.EmbedConfig{
			Enabled:        authCC.Embed.Enabled,
			AllowedOrigins: authCC.Embed.AllowedOrigins,
		},
		HTTPClient: proxyClient,
	})
	if err != nil {
		proxyClient.CloseIdleConnections()
		return nil, err
	}

	c.ExtraRoutes = append(c.ExtraRoutes, page)
	txpv1.InstallSessionAuth(c, manager, txpv1.SessionAuthConfig{
		AuthorizeURL: page.AuthorizeURL,
	})
	return &sessionAuth{manager: manager, page: page}, nil
}

// close drops the in-memory authorizations and credentials and releases the
// idle connections of the login proxy client. It is idempotent and safe on a
// nil receiver.
func (a *sessionAuth) close() {
	if a == nil {
		return
	}
	a.closeOnce.Do(func() {
		if a.manager != nil {
			a.manager.Close()
		}
		if a.page != nil {
			a.page.Close()
		}
	})
}
