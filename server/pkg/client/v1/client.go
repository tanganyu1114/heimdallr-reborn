// Package v1 is the Heimdallr client SDK.
//
// # Authentication
//
// An authenticated client is built in one of two ways, both bind the
// credentials to the returned client instance only:
//
//	cfg := v1.NewConfig()
//	cfg.ServerAddress = addr
//	cfg.APIKey, cfg.APISecret = apiKey, apiSecret
//	client, err := cfg.Complete().NewClient()
//
// or, without going through the configuration:
//
//	client, err := v1.NewClientWithMiddlewares(addr, httpClient, map[string]mwclientv1.Middleware{
//	    mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware(apiKey, apiSecret, 60),
//	})
//
// # Breaking change
//
// NewClient used to inherit the authentication middleware that
// CompletedConfig.NewClient registered as a side effect in the process wide
// middleware registry, so every client created afterwards silently reused the
// credentials of the last CompletedConfig. That side effect is gone, and
// NewClient now only loads the middlewares registered explicitly through
// middleware.Register. Callers that relied on the old behaviour must migrate
// to one of the two constructors above, or register the middleware themselves.
package v1

import (
	"context"
	"net/http"
	"sync"

	epclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/endpoint"
	mwclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
	txpclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/transport"

	logV1 "github.com/ClessLi/component-base/pkg/log/v1"
)

var clientContext context.Context

// emptyRegistryWarnOnce keeps the warning about an empty middleware registry
// from being repeated on every NewClient call.
var emptyRegistryWarnOnce sync.Once

// Client is the main Heimdallr API client
type Client struct {
	client  *http.Client
	baseURL string
	svcclientv1.Factory
}

// Authz returns the authentication and authorization service
func (c *Client) Authz() svcclientv1.AuthService {
	return c.Factory.Authz()
}

// Apis returns the API management service
func (c *Client) Apis() svcclientv1.ApiService {
	return c.Factory.Apis()
}

// Close closes the client
func (c *Client) Close() error {
	return nil
}

// newClientWithMiddlewares creates a new client instance with the given middlewares
func newClientWithMiddlewares(ctx context.Context, client *http.Client, baseURL string, mws map[string]mwclientv1.Middleware) (*Client, error) {
	txp, err := txpclientv1.NewTransport(client, baseURL)
	if err != nil {
		return nil, err
	}

	for name, mw := range mws {
		logV1.Infof("Loading middleware: %q", name)
		txp = mw(txp)
	}

	ep, err := epclientv1.NewEndpoint(txp)
	if err != nil {
		return nil, err
	}

	svc, err := svcclientv1.NewService(ctx, ep)
	if err != nil {
		return nil, err
	}

	return &Client{
		client:  client,
		baseURL: baseURL,
		Factory: svc,
	}, nil
}

// NewClient creates a new Heimdallr API client from the middlewares registered
// in the global registry.
//
// BREAKING CHANGE: this function does NOT add the authentication middleware
// anymore. CompletedConfig.NewClient used to register the authentication
// middleware globally as a side effect, so every later call to NewClient
// silently inherited the credentials of the last CompletedConfig. That side
// effect is gone, credentials are now bound to the client instance that created
// them, and a client built here sends no X-Token header unless the middleware
// was registered explicitly.
//
// Migration paths:
//
//   - Prefer CompletedConfig.NewClient, it binds the authentication middleware
//     to the returned client only:
//
//     cfg := v1.NewConfig()
//     cfg.ServerAddress = addr
//     cfg.APIKey, cfg.APISecret = apiKey, apiSecret
//     client, err := cfg.Complete().NewClient()
//
//   - Or pass the authentication middleware explicitly, this keeps several
//     clients with different credentials isolated from each other:
//
//     client, err := v1.NewClientWithMiddlewares(addr, httpClient, map[string]mwclientv1.Middleware{
//     mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware(apiKey, apiSecret, 60),
//     })
//
//   - Registering the middleware globally with mwclientv1.Register still works
//     and is not affected by this change, but the registration is shared by
//     every client of the process and the last registration wins, so it must
//     not be used with more than one set of credentials.
func NewClient(baseURL string, httpClient *http.Client) (*Client, error) {
	mws := mwclientv1.GetMiddlewares()
	if len(mws) == 0 {
		emptyRegistryWarnOnce.Do(func() {
			logV1.Warnf("%s", "v1.NewClient: the global middleware registry is empty, "+
				"the returned client sends no X-Token header and the server will "+
				"reject authenticated endpoints. Use CompletedConfig.NewClient or "+
				"NewClientWithMiddlewares to authenticate, this warning is emitted once.")
		})
	}
	return NewClientWithMiddlewares(baseURL, httpClient, mws)
}

// NewClientWithMiddlewares creates a new Heimdallr API client with the given
// middlewares. They are bound to the returned client only, nothing is written
// to the global registry.
//
// Use it to authenticate without going through CompletedConfig:
//
//	client, err := v1.NewClientWithMiddlewares(addr, httpClient, map[string]mwclientv1.Middleware{
//	    mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware(apiKey, apiSecret, 60),
//	})
//
// The last argument of AuthMiddleware is the buffer time in seconds, the SDK
// re-authenticates once the remaining validity of the cached token drops below
// it. Unlike CompletedConfig.NewClient this function applies no fallback, a
// value lower than or equal to 0 makes the SDK re-authenticate on every
// request.
func NewClientWithMiddlewares(baseURL string, httpClient *http.Client, mws map[string]mwclientv1.Middleware) (*Client, error) {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	if clientContext == nil {
		clientContext = context.Background()
	}

	return newClientWithMiddlewares(clientContext, httpClient, baseURL, mws)
}

// NewClientWithMiddlewaresAndContext creates a new Heimdallr API client bound to
// the given context instead of the process wide context of SetClientContext.
//
// The services of the client capture the context they are built with, so a
// process that serves many callers has to build one client per request. That is
// what this constructor is for: put the credential of the caller into ctx, for
// instance under mwauthv1.RequestTokenKey, build the client here and every
// request of that client carries that credential and only that one. The context
// is never stored in a shared place, two calls never see each other.
//
// The other arguments behave like NewClientWithMiddlewares, which this function
// delegates to. A nil httpClient becomes an http.ClientOptions without timeout and a
// nil ctx becomes context.Background.
func NewClientWithMiddlewaresAndContext(
	ctx context.Context,
	httpClient *http.Client,
	baseURL string,
	mws map[string]mwclientv1.Middleware,
) (*Client, error) {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	return newClientWithMiddlewares(ctx, httpClient, baseURL, mws)
}

// SetClientContext sets the global client context
func SetClientContext(ctx context.Context) {
	clientContext = ctx
}
