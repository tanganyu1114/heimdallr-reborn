package hmdrmcp

import (
	"net/http"
	"sync"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
	mcpmwv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/middleware/v1"
	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	logV1 "github.com/ClessLi/component-base/pkg/log/v1"

	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	middlewarev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/middleware/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	localstorev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1/local"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
)

// clientFactory builds the shared HTTP client of the downstream API calls.
//
// The assembly hands the constructor in instead of a ready client, so this
// file never names the options package and the client has exactly one owner:
// the hooks build it when the store is initialized and release it on shutdown.
type clientFactory func() (*http.Client, error)

// bizHooks implements the generic MCP server business lifecycle hooks for the
// Heimdallr MCP service.
//
// Each method only delegates to its own layer constructor; no cross-layer
// assembly happens here (the generic server owns the initialization order).
// The downstream dependencies are created by the server assembly and injected
// here, which keeps this file free of the options package.
type bizHooks struct {
	// baseURL is the address of the Heimdallr API server the store talks to.
	baseURL string

	// newClient builds the shared HTTP client of the downstream API calls;
	// the store builds one SDK client per request on top of it, because the
	// SDK services capture the context they are built with.
	newClient clientFactory

	// apiClient is the shared HTTP client built by InitStore. It is held
	// here because the hooks are its only owner: the store borrows it.
	apiClient *http.Client

	// answers is the connectivity cache and probe gate shared by every call.
	answers *localstorev1.ConnectivityAnswers

	// requireConfirm gates the write methods behind their confirmation flag.
	requireConfirm bool

	// auth owns the process memory state of the elicitation sign-in and the
	// login proxy client. It is nil when the feature is disabled.
	auth *sessionAuth

	// closeOnce guards the release of the shared HTTP client because the
	// framework may reach the shutdown from more than one cleanup path.
	closeOnce sync.Once
}

// Compile-time check that bizHooks satisfies the generic server contract.
var _ genericserver.MCPServerBizHooks[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory] = (*bizHooks)(nil)

// newBizHooks creates the business hooks from the injected downstream
// dependencies.
func newBizHooks(
	baseURL string,
	newClient clientFactory,
	answers *localstorev1.ConnectivityAnswers,
	requireConfirm bool,
	auth *sessionAuth,
) *bizHooks {
	return &bizHooks{
		baseURL:        baseURL,
		newClient:      newClient,
		answers:        answers,
		requireConfirm: requireConfirm,
		auth:           auth,
	}
}

// InitStore builds the shared HTTP client and the store layer on top of it.
//
// The client is built here rather than by the assembly so its whole lifecycle
// lives in this file: the store only borrows it and never closes it.
func (h *bizHooks) InitStore() (storev1.Factory, error) {
	client, err := h.newClient()
	if err != nil {
		return nil, err
	}
	h.apiClient = client
	return localstorev1.NewStoreFactory(h.baseURL, client, h.answers)
}

// InitService creates the service factory from the store instance.
func (h *bizHooks) InitService(store storev1.Factory) (svcv1.Factory, error) {
	return svcv1.NewServiceFactory(store, svcv1.WithRequireConfirm(h.requireConfirm)), nil
}

// RegisteredMiddlewares returns the middlewares the run options select from.
func (h *bizHooks) RegisteredMiddlewares() (mcpmwv1.Middlewares[svcv1.Factory], error) {
	return middlewarev1.Middlewares(), nil
}

// InitEndpoints initializes the endpoint layer from the middleware-wrapped service factory.
func (h *bizHooks) InitEndpoints(service svcv1.Factory) (epv1.EndpointsFactory, error) {
	return epv1.NewEndpoints(service), nil
}

// InitTransport initializes the transport layer from the endpoint set.
func (h *bizHooks) InitTransport(endpoints epv1.EndpointsFactory) (txpv1.Factory, error) {
	return txpv1.NewFactory(endpoints), nil
}

// MethodRegistrations declares the methods to register from the initialized
// transport factory, delegating to the pure declaration in register.go.
func (h *bizHooks) MethodRegistrations(transport txpv1.Factory) ([]mcpregisterv1.MethodRegistration, error) {
	return txpv1.NewMethodRegistrations(transport), nil
}

// Startup is called before the server starts listening. The store needs no
// preparation: it owns no background goroutine and connects only when a
// caller arrives.
func (h *bizHooks) Startup() error {
	logV1.Debug("Heimdallr MCP business resources started")
	return nil
}

// Shutdown releases the resources of the business layers.
//
// The connectivity cache needs no flush, it only holds probe answers that can
// be produced again. The shared HTTP client belongs to the hooks, so this is
// where its idle connections are released: the store never closes a client it
// only borrows. The session authentication, when enabled, drops its in-memory
// authorizations and credentials and releases the login proxy client here as
// well.
func (h *bizHooks) Shutdown() error {
	h.closeOnce.Do(func() {
		if h.apiClient != nil {
			h.apiClient.CloseIdleConnections()
		}
		h.auth.close()
	})
	return nil
}
