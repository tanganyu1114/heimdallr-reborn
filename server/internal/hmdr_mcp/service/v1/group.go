package v1

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// groupService serves the groups of the inventory.
type groupService struct {
	factory *serviceFactory
}

// Get reads one group by identifier.
func (s *groupService) Get(
	ctx context.Context, req mcpapiv1.GroupGetReq,
) (mcpapiv1.GroupGetResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.GroupGetResp{}, err
	}
	if req.ID <= 0 {
		return mcpapiv1.GroupGetResp{}, invalidArgument("the group id must be greater than 0")
	}
	group, err := s.factory.store.Groups().Get(ctx, &apiv1.IDOptions{ID: req.ID})
	if err != nil {
		return mcpapiv1.GroupGetResp{}, err
	}
	return mcpapiv1.GroupGetResp{Group: NewGroupView(group)}, nil
}

// List reads one page of groups.
func (s *groupService) List(
	ctx context.Context, req mcpapiv1.GroupListReq,
) (mcpapiv1.GroupListResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.GroupListResp{}, err
	}
	page, pageSize, err := normalizePage(req.Page, req.PageSize)
	if err != nil {
		return mcpapiv1.GroupListResp{}, err
	}
	groups, err := s.factory.store.Groups().List(ctx, &apiv1.ListOptions{Page: page, PageSize: pageSize})
	if err != nil {
		return mcpapiv1.GroupListResp{}, err
	}
	if groups == nil {
		return mcpapiv1.GroupListResp{}, nil
	}
	items := make([]mcpapiv1.GroupView, 0, len(groups.Items))
	for _, group := range groups.Items {
		items = append(items, NewGroupView(group))
	}
	return mcpapiv1.GroupListResp{TotalCount: groups.TotalCount, Items: items}, nil
}
