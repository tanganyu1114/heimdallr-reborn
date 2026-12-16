package decoder

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewGetProxyServiceInfoDecoder decodes the request of the proxied-services
// read.
func NewGetProxyServiceInfoDecoder() mcptransportv1.Decoder[wirev1.GetProxyServiceInfoRequest, mcpapiv1.GetProxyServiceInfoReq] {
	return func(_ context.Context, req wirev1.GetProxyServiceInfoRequest) (mcpapiv1.GetProxyServiceInfoReq, error) {
		return mcpapiv1.GetProxyServiceInfoReq{Options: webServerOptions(req.WebServerTarget)}, nil
	}
}

// NewConnectivityCheckDecoder decodes the request of the connectivity probe.
func NewConnectivityCheckDecoder() mcptransportv1.Decoder[wirev1.ConnectivityCheckRequest, mcpapiv1.ConnectivityCheckReq] {
	return func(_ context.Context, req wirev1.ConnectivityCheckRequest) (mcpapiv1.ConnectivityCheckReq, error) {
		return mcpapiv1.ConnectivityCheckReq{Options: apiv1.ConnectivityCheckOfProxiedServersRequestOptions{
			WebServerOptions: webServerOptions(req.WebServerTarget),
			ConfigContextPos: configContextPos(req.ContextPos),
		}}, nil
	}
}

// NewExportProxyServiceInfoDecoder decodes the request of the workbook export.
func NewExportProxyServiceInfoDecoder() mcptransportv1.Decoder[wirev1.ExportProxyServiceInfoRequest, mcpapiv1.ExportProxyServiceInfoReq] {
	return func(_ context.Context, req wirev1.ExportProxyServiceInfoRequest) (mcpapiv1.ExportProxyServiceInfoReq, error) {
		return mcpapiv1.ExportProxyServiceInfoReq{Options: webServerOptions(req.WebServerTarget)}, nil
	}
}
