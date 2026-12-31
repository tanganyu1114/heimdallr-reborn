package encoder

import (
	"context"
	"encoding/base64"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewGetProxyServiceInfoEncoder encodes the answer of the proxied-services
// read.
func NewGetProxyServiceInfoEncoder() mcptransportv1.Encoder[mcpapiv1.ProxyServiceInfoResp, wirev1.ProxyServiceInfoResponse] {
	return func(_ context.Context, resp mcpapiv1.ProxyServiceInfoResp) (wirev1.ProxyServiceInfoResponse, error) {
		items := make([]wirev1.ProxyServiceInfoView, 0, len(resp.Items))
		for _, item := range resp.Items {
			items = append(items, proxyServiceInfoView(item))
		}
		return wirev1.ProxyServiceInfoResponse{Items: items}, nil
	}
}

// NewConnectivityCheckEncoder encodes the answer of the connectivity probe.
func NewConnectivityCheckEncoder() mcptransportv1.Encoder[mcpapiv1.ConnectivityCheckResp, wirev1.ConnectivityCheckResponse] {
	return func(_ context.Context, resp mcpapiv1.ConnectivityCheckResp) (wirev1.ConnectivityCheckResponse, error) {
		return wirev1.ConnectivityCheckResponse{Info: proxyServiceInfoView(resp.Info)}, nil
	}
}

// proxyServiceInfoView converts one proxied service to its wire form.
//
// The proxy address of the answer carries the connectivity state the probe
// observed, so the whole tree is copied field by field.
func proxyServiceInfoView(info mcpapiv1.ProxyServiceInfoView) wirev1.ProxyServiceInfoView {
	addresses := make([]wirev1.ProxiedAddressView, 0, len(info.ProxyAddress))
	for _, address := range info.ProxyAddress {
		addresses = append(addresses, wirev1.ProxiedAddressView{
			DomainName: address.DomainName,
			Port:       address.Port,
			Sockets:    socketsView(address.Sockets),
			ResolveErr: resolveErrorView(address.ResolveErr),
		})
	}
	return wirev1.ProxyServiceInfoView{
		ServerName:          info.ServerName,
		ServerPort:          info.ServerPort,
		Location:            info.Location,
		IfCondition:         info.IfCondition,
		ProxyOriginalURL:    info.ProxyOriginalURL,
		ProxyURI:            info.ProxyURI,
		ProxyProtocol:       info.ProxyProtocol,
		ProxyAddress:        addresses,
		ProxyServiceComment: info.ProxyServiceComment,
		ContextPos: wirev1.ContextPositionView{
			Config:         info.ContextPos.Config,
			ContextPosPath: info.ContextPos.ContextPosPath,
		},
		ProxyTLSClient: proxyTLSClientView(info.ProxyTLSClient),
		ServerTLS:      serverTLSView(info.ServerTLS),
	}
}

// proxyTLSClientView converts the client side mutual TLS summary of one proxied
// service to its wire form.
func proxyTLSClientView(cfg *mcpapiv1.ProxyTLSClientView) *wirev1.ProxyTLSClientView {
	if cfg == nil {
		return nil
	}
	return &wirev1.ProxyTLSClientView{
		Enabled:        cfg.Enabled,
		Certificate:    cfg.Certificate,
		CertificateKey: cfg.CertificateKey,
	}
}

// serverTLSView converts the server TLS summary of one proxied service to its
// wire form.
func serverTLSView(cfg *mcpapiv1.ServerTLSView) *wirev1.ServerTLSView {
	if cfg == nil {
		return nil
	}
	return &wirev1.ServerTLSView{
		Enabled:        cfg.Enabled,
		Certificate:    cfg.Certificate,
		CertificateKey: cfg.CertificateKey,
	}
}

// socketsView converts the sockets of one proxy address to their wire form.
func socketsView(sockets []mcpapiv1.SocketView) []*wirev1.SocketView {
	views := make([]*wirev1.SocketView, 0, len(sockets))
	for _, socket := range sockets {
		views = append(views, &wirev1.SocketView{
			IPv4:            socket.IPv4,
			Port:            socket.Port,
			TCPConnectivity: socket.TCPConnectivity,
			UDPConnectivity: socket.UDPConnectivity,
		})
	}
	return views
}

// resolveErrorView converts the reason an address could not be resolved.
func resolveErrorView(resolveErr *mcpapiv1.ResolveErrorView) *wirev1.ResolveErrorView {
	if resolveErr == nil {
		return nil
	}
	return &wirev1.ResolveErrorView{
		Message: resolveErr.Message,
		Error:   resolveErr.Error,
		Code:    resolveErr.Code,
	}
}

// NewExportProxyServiceInfoEncoder encodes the answer of the workbook export.
//
// The workbook travels as standard base64 text: a tool answer is JSON, and raw
// bytes would either have to become an integer array or be lost.
func NewExportProxyServiceInfoEncoder() mcptransportv1.Encoder[mcpapiv1.ExportProxyServiceInfoResp, wirev1.ExportProxyServiceInfoResponse] {
	return func(_ context.Context, resp mcpapiv1.ExportProxyServiceInfoResp) (wirev1.ExportProxyServiceInfoResponse, error) {
		return wirev1.ExportProxyServiceInfoResponse{
			FileName: resp.FileName,
			Workbook: base64.StdEncoding.EncodeToString(resp.Workbook),
		}, nil
	}
}
