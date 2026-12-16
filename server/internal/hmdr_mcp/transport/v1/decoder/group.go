package decoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewGroupGetDecoder decodes the request of the group read tool.
func NewGroupGetDecoder() mcptransportv1.Decoder[wirev1.GroupGetRequest, mcpapiv1.GroupGetReq] {
	return func(_ context.Context, req wirev1.GroupGetRequest) (mcpapiv1.GroupGetReq, error) {
		return mcpapiv1.GroupGetReq{ID: req.ID}, nil
	}
}

// NewGroupListDecoder decodes the request of the group list tool.
func NewGroupListDecoder() mcptransportv1.Decoder[wirev1.GroupListRequest, mcpapiv1.GroupListReq] {
	return func(_ context.Context, req wirev1.GroupListRequest) (mcpapiv1.GroupListReq, error) {
		return mcpapiv1.GroupListReq{Page: req.Page, PageSize: req.PageSize}, nil
	}
}
