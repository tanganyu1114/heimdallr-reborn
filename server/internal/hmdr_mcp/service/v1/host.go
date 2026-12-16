package v1

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// hostService serves the hosts of the inventory.
type hostService struct {
	factory *serviceFactory
}

// Get reads one host by identifier.
//
// The answer is a view of the record: the agent token it carries never leaves
// the process.
func (s *hostService) Get(
	ctx context.Context, req mcpapiv1.HostGetReq,
) (mcpapiv1.HostGetResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.HostGetResp{}, err
	}
	if req.ID <= 0 {
		return mcpapiv1.HostGetResp{}, invalidArgument("the host id must be greater than 0")
	}
	host, err := s.factory.store.Hosts().Get(ctx, &apiv1.IDOptions{ID: req.ID})
	if err != nil {
		return mcpapiv1.HostGetResp{}, err
	}
	return mcpapiv1.HostGetResp{Host: NewHostView(host)}, nil
}

// List reads one page of hosts.
func (s *hostService) List(
	ctx context.Context, req mcpapiv1.HostListReq,
) (mcpapiv1.HostListResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.HostListResp{}, err
	}
	page, pageSize, err := normalizePage(req.Page, req.PageSize)
	if err != nil {
		return mcpapiv1.HostListResp{}, err
	}
	hosts, err := s.factory.store.Hosts().List(ctx, &apiv1.ListOptions{Page: page, PageSize: pageSize})
	if err != nil {
		return mcpapiv1.HostListResp{}, err
	}
	if hosts == nil {
		return mcpapiv1.HostListResp{}, nil
	}
	items := make([]mcpapiv1.HostView, 0, len(hosts.Items))
	for _, host := range hosts.Items {
		items = append(items, NewHostView(host))
	}
	return mcpapiv1.HostListResp{TotalCount: hosts.TotalCount, Items: items}, nil
}

// NewHostView drops the secret of the inventory record.
//
// It stays in the service layer instead of the contract package: stripping the
// agent token is a rule of the service, not part of the wire contract.
func NewHostView(host *apiv1.Host) mcpapiv1.HostView {
	if host == nil {
		return mcpapiv1.HostView{}
	}
	return mcpapiv1.HostView{
		ID:          host.ID,
		CreatedAt:   host.CreatedAt,
		UpdatedAt:   host.UpdatedAt,
		GroupID:     host.GroupId,
		Name:        host.Name,
		Description: host.Description,
		Status:      host.Status,
		IPAddr:      host.Ipaddr,
		Port:        host.Port,
		Sequence:    host.Sequence,
	}
}
