package encoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// groupView converts a domain group to its wire form.
func groupView(group mcpapiv1.GroupView) wirev1.GroupView {
	return wirev1.GroupView{
		ID:          group.ID,
		CreatedAt:   group.CreatedAt,
		UpdatedAt:   group.UpdatedAt,
		Name:        group.Name,
		Description: group.Description,
		Sequence:    group.Sequence,
	}
}

// groupPageResponse converts one page of groups to its wire form.
func groupPageResponse(resp mcpapiv1.GroupListResp) wirev1.GroupListResponse {
	items := make([]*wirev1.GroupView, 0, len(resp.Items))
	for _, group := range resp.Items {
		view := groupView(group)
		items = append(items, &view)
	}
	return wirev1.GroupListResponse{TotalCount: resp.TotalCount, Items: items}
}

// NewGroupGetEncoder encodes the answer of the group read tool.
func NewGroupGetEncoder() mcptransportv1.Encoder[mcpapiv1.GroupGetResp, wirev1.GroupGetResponse] {
	return func(_ context.Context, resp mcpapiv1.GroupGetResp) (wirev1.GroupGetResponse, error) {
		group := groupView(resp.Group)
		return wirev1.GroupGetResponse{Group: &group}, nil
	}
}

// NewGroupListEncoder encodes the answer of the group list tool.
func NewGroupListEncoder() mcptransportv1.Encoder[mcpapiv1.GroupListResp, wirev1.GroupListResponse] {
	return func(_ context.Context, resp mcpapiv1.GroupListResp) (wirev1.GroupListResponse, error) {
		return groupPageResponse(resp), nil
	}
}
