package encoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// hostView converts a domain host to its wire form.
func hostView(host mcpapiv1.HostView) wirev1.HostView {
	return wirev1.HostView{
		ID:          host.ID,
		CreatedAt:   host.CreatedAt,
		UpdatedAt:   host.UpdatedAt,
		GroupID:     host.GroupID,
		Name:        host.Name,
		Description: host.Description,
		Status:      host.Status,
		IPAddr:      host.IPAddr,
		Port:        host.Port,
		Sequence:    host.Sequence,
	}
}

// hostPageResponse converts one page of hosts to its wire form.
func hostPageResponse(resp mcpapiv1.HostListResp) wirev1.HostListResponse {
	items := make([]wirev1.HostView, 0, len(resp.Items))
	for _, host := range resp.Items {
		items = append(items, hostView(host))
	}
	return wirev1.HostListResponse{TotalCount: resp.TotalCount, Items: items}
}

// NewHostGetEncoder encodes the answer of the host read tool.
func NewHostGetEncoder() mcptransportv1.Encoder[mcpapiv1.HostGetResp, wirev1.HostGetResponse] {
	return func(_ context.Context, resp mcpapiv1.HostGetResp) (wirev1.HostGetResponse, error) {
		return wirev1.HostGetResponse{Host: hostView(resp.Host)}, nil
	}
}

// NewHostListEncoder encodes the answer of the host list tool.
func NewHostListEncoder() mcptransportv1.Encoder[mcpapiv1.HostListResp, wirev1.HostListResponse] {
	return func(_ context.Context, resp mcpapiv1.HostListResp) (wirev1.HostListResponse, error) {
		return hostPageResponse(resp), nil
	}
}
