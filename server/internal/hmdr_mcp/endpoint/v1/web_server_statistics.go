package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// webServerStatisticsEndpoints serves the proxied services of the web servers.
type webServerStatisticsEndpoints struct {
	factory *endpointsFactory
}

// GetProxyServiceInfo returns the endpoint of the proxied service list read.
func (e *webServerStatisticsEndpoints) GetProxyServiceInfo() Endpoint[mcpapiv1.GetProxyServiceInfoReq, mcpapiv1.ProxyServiceInfoResp] {
	return func(ctx context.Context, req mcpapiv1.GetProxyServiceInfoReq) (mcpapiv1.ProxyServiceInfoResp, error) {
		return e.factory.service.WebServerStatistics().GetProxyServiceInfo(ctx, req)
	}
}

// ConnectivityCheckOfProxyService returns the endpoint of the connectivity
// check.
func (e *webServerStatisticsEndpoints) ConnectivityCheckOfProxyService() Endpoint[mcpapiv1.ConnectivityCheckReq, mcpapiv1.ConnectivityCheckResp] {
	return func(ctx context.Context, req mcpapiv1.ConnectivityCheckReq) (mcpapiv1.ConnectivityCheckResp, error) {
		return e.factory.service.WebServerStatistics().ConnectivityCheckOfProxyService(ctx, req)
	}
}

// ExportProxyServiceInfoToExcel returns the endpoint of the workbook export.
func (e *webServerStatisticsEndpoints) ExportProxyServiceInfoToExcel() Endpoint[mcpapiv1.ExportProxyServiceInfoReq, mcpapiv1.ExportProxyServiceInfoResp] {
	return func(ctx context.Context, req mcpapiv1.ExportProxyServiceInfoReq) (mcpapiv1.ExportProxyServiceInfoResp, error) {
		return e.factory.service.WebServerStatistics().ExportProxyServiceInfoToExcel(ctx, req)
	}
}
