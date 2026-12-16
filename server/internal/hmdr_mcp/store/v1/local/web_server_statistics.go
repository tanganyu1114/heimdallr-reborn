package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
)

// webServerStatisticsAccess reads the proxied services of a web server and
// probes them.
type webServerStatisticsAccess struct {
	owner *storeFactory
}

// GetProxyServiceInfo reads the proxied services of one web server.
func (a *webServerStatisticsAccess) GetProxyServiceInfo(
	ctx context.Context, opts *apiv1.WebServerOptions,
) ([]apiv1.ProxyServiceInfo, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) ([]apiv1.ProxyServiceInfo, error) {
		return c.WebServerStatistics().GetProxyServiceInfo(opts)
	})
}

// ConnectivityCheckOfProxyService probes one proxied service.
//
// A repeated check of the same proxied service must not read as a port scan to
// the upstream firewall, so the answer may come from the cache and the real
// probe is bounded by the gate. The provenance of the answer travels through
// the MetaHolder of the request context; the transport layer publishes it.
func (a *webServerStatisticsAccess) ConnectivityCheckOfProxyService(
	ctx context.Context, opts *apiv1.ConnectivityCheckOfProxiedServersRequestOptions,
) (apiv1.ProxyServiceInfo, error) {
	credential, err := token.Require(ctx)
	if err != nil {
		return apiv1.ProxyServiceInfo{}, err
	}

	identity := probe.AnonymousCaller
	if a.owner.answers.IsolatesByIdentity() {
		identity = token.Fingerprint(credential)
	}
	key := probe.NewIdentity(identity, opts.ServerName, opts.Config, opts.ContextPosPath)
	target := probe.Target(opts.ServerName, opts.Config, opts.ContextPosPath)

	info, origin, err := a.owner.answers.GetOrProbe(ctx, key, target,
		func(ctx context.Context) (apiv1.ProxyServiceInfo, error) {
			client, clientErr := a.owner.clients.build(ctx)
			if clientErr != nil {
				return apiv1.ProxyServiceInfo{}, clientErr
			}
			answer, probeErr := client.WebServerStatistics().ConnectivityCheckOfProxyService(opts)
			if probeErr != nil {
				return apiv1.ProxyServiceInfo{}, mapSDKError(probeErr)
			}
			return answer, nil
		})
	if err != nil {
		return info, err
	}
	if holder := mcpapiv1.MetaHolderFromContext(ctx); holder != nil {
		holder.Set(origin.FromCache, origin.Stale, origin.CheckedAt)
	}
	return info, nil
}

// ExportProxyServiceInfoToExcel renders the proxied services of one web server
// as an Excel workbook.
func (a *webServerStatisticsAccess) ExportProxyServiceInfoToExcel(
	ctx context.Context, opts *apiv1.WebServerOptions,
) ([]byte, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) ([]byte, error) {
		return c.WebServerStatistics().ExportProxyServiceInfoToExcel(opts)
	})
}
