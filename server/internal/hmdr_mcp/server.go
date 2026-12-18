package hmdrmcp

import (
	"context"

	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	logV1 "github.com/ClessLi/component-base/pkg/log/v1"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/config"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/options"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	localstorev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1/local"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
)

// createHeimdallrMCPServer creates the generic MCP server of the service.
//
// It applies the parsed configuration to the framework server configuration
// (the business side of the pipeline included), creates the downstream
// dependencies of the store layer from their completed configuration (the
// constructor of the shared API client and the connectivity cache) and hands
// both over to the business hooks, which build the five layers. When the
// elicitation sign-in is enabled, the session authentication mounts its
// authorization routes and receive middleware before the configuration is
// completed. The generic server owns the SDK, the JSON-RPC handling, the
// session lifecycle and the graceful shutdown; the hooks own the shared HTTP
// client and release it on shutdown.
func createHeimdallrMCPServer(cfg *config.Config) (*genericserver.GenericMCPServer[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory], error) {
	logV1.Debug("create Heimdallr MCP server...")

	serverConfig := genericserver.NewMCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()
	if err := cfg.ApplyTo(serverConfig); err != nil {
		return nil, err
	}

	// The framework enables both by default. They mount unauthenticated pprof
	// and prometheus endpoints next to the MCP entry, which widens the exposure
	// of a service that only publishes tools; neither is part of the surface
	// this service offers.
	serverConfig.EnableProfiling = false
	serverConfig.EnableMetrics = false

	logV1.Debug("resolving the downstream API client configuration...")
	clientCC := cfg.ClientOptions.Complete().ToCompletedConfig()

	// Session authentication must be installed before Complete, which copies
	// the extra route and receive middleware slices once. With auth disabled
	// the state stays nil and the behavior is unchanged.
	var authState *sessionAuth
	authCC := cfg.Auth.Complete().ToCompletedConfig()
	if authCC.Enabled {
		logV1.Debug("installing the elicitation session authentication...")
		installed, err := newSessionAuth(serverConfig, authCC, clientCC)
		if err != nil {
			return nil, err
		}
		authState = installed
	} else {
		logV1.Info("the elicitation session authentication is disabled; callers must present an explicit Heimdallr token")
	}

	logV1.Debug("creating the connectivity cache...")
	answers := newConnectivityCache(cfg.ConnectivityOptions.Complete())

	completed := serverConfig.Complete()
	hooks := newBizHooks(clientCC.BaseURL, clientCC.NewClient, answers, cfg.Methods.RequireConfirm, authState)

	logV1.Debug("Heimdallr MCP server created successfully")
	return completed.NewMCPServer(context.Background(), hooks), nil
}

// newConnectivityCache builds the shared connectivity cache from the completed
// option section.
//
// The option section is made of plain values of the options package and names
// no type of the store or of the probe components (it only reuses the
// documented default constants of probe); the mapping onto the probe settings
// lives here, in the assembly.
func newConnectivityCache(cfg *options.CompletedConnectivityOptions) *localstorev1.ConnectivityAnswers {
	if cfg == nil || cfg.ConnectivityOptions == nil {
		return localstorev1.NewConnectivityAnswers(nil, nil)
	}
	return localstorev1.NewConnectivityAnswers(
		&probe.CacheSettings{
			Enabled:           cfg.Enabled,
			SuccessTTL:        cfg.SuccessTTL,
			FailureTTL:        cfg.FailureTTL,
			Jitter:            cfg.Jitter,
			MaxEntries:        cfg.MaxEntries,
			IdentityIsolation: cfg.IdentityIsolation,
			InvalidateOnWrite: cfg.InvalidateOnWrite,
		},
		&probe.GateSettings{
			MinInterval:   cfg.MinInterval,
			MaxConcurrent: cfg.MaxConcurrent,
		},
	)
}
