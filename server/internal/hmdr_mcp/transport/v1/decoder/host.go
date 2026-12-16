package decoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewHostGetDecoder decodes the request of the host read tool.
func NewHostGetDecoder() mcptransportv1.Decoder[wirev1.HostGetRequest, mcpapiv1.HostGetReq] {
	return func(_ context.Context, req wirev1.HostGetRequest) (mcpapiv1.HostGetReq, error) {
		return mcpapiv1.HostGetReq{ID: req.ID}, nil
	}
}

// NewHostListDecoder decodes the request of the host list tool.
func NewHostListDecoder() mcptransportv1.Decoder[wirev1.HostListRequest, mcpapiv1.HostListReq] {
	return func(_ context.Context, req wirev1.HostListRequest) (mcpapiv1.HostListReq, error) {
		return mcpapiv1.HostListReq{Page: req.Page, PageSize: req.PageSize}, nil
	}
}
