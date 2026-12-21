package v1

import (
	"context"
	"fmt"
	"time"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// webServerStatisticsService serves the proxied services of the web servers.
type webServerStatisticsService struct {
	factory *serviceFactory
}

// GetProxyServiceInfo reads the proxied services of one web server.
func (s *webServerStatisticsService) GetProxyServiceInfo(
	ctx context.Context, req mcpapiv1.GetProxyServiceInfoReq,
) (mcpapiv1.ProxyServiceInfoResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.ProxyServiceInfoResp{}, err
	}
	if err := requireWebServerTarget(req.Options.GroupID, req.Options.HostID, req.Options.ServerName); err != nil {
		return mcpapiv1.ProxyServiceInfoResp{}, err
	}
	infos, err := s.factory.store.WebServerStatistics().GetProxyServiceInfo(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.ProxyServiceInfoResp{}, err
	}
	return mcpapiv1.ProxyServiceInfoResp{Items: NewProxyServiceInfosView(infos)}, nil
}

// ConnectivityCheckOfProxyService probes one proxied service.
//
// The answer does not say whether it came from the cache: the transport layer
// publishes that in the _meta of the result, where it belongs.
func (s *webServerStatisticsService) ConnectivityCheckOfProxyService(
	ctx context.Context, req mcpapiv1.ConnectivityCheckReq,
) (mcpapiv1.ConnectivityCheckResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.ConnectivityCheckResp{}, err
	}
	if err := requireWebServerTarget(req.Options.GroupID, req.Options.HostID, req.Options.ServerName); err != nil {
		return mcpapiv1.ConnectivityCheckResp{}, err
	}
	if err := requireConfigName(req.Options.Config); err != nil {
		return mcpapiv1.ConnectivityCheckResp{}, err
	}
	info, err := s.factory.store.WebServerStatistics().ConnectivityCheckOfProxyService(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.ConnectivityCheckResp{}, err
	}
	return mcpapiv1.ConnectivityCheckResp{Info: NewProxyServiceInfoView(info)}, nil
}

// ExportProxyServiceInfoToExcel renders the proxied services of one web server
// as an Excel workbook.
func (s *webServerStatisticsService) ExportProxyServiceInfoToExcel(
	ctx context.Context, req mcpapiv1.ExportProxyServiceInfoReq,
) (mcpapiv1.ExportProxyServiceInfoResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.ExportProxyServiceInfoResp{}, err
	}
	if err := requireWebServerTarget(req.Options.GroupID, req.Options.HostID, req.Options.ServerName); err != nil {
		return mcpapiv1.ExportProxyServiceInfoResp{}, err
	}
	workbook, err := s.factory.store.WebServerStatistics().ExportProxyServiceInfoToExcel(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.ExportProxyServiceInfoResp{}, err
	}
	if len(workbook) == 0 {
		return mcpapiv1.ExportProxyServiceInfoResp{}, code.WithCode(code.ErrBackendError,
			"the Heimdallr backend answered an empty workbook for %s", req.Options.ServerName)
	}
	return mcpapiv1.ExportProxyServiceInfoResp{
		FileName: fmt.Sprintf("proxy-services-%s-%s.xlsx", req.Options.ServerName,
			time.Now().Format("20060102T150405")),
		Workbook: workbook,
	}, nil
}
