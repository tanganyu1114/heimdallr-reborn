package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// groupEndpoints serves the groups of the inventory.
type groupEndpoints struct {
	factory *endpointsFactory
}

// Get returns the endpoint of the single group read.
func (e *groupEndpoints) Get() Endpoint[mcpapiv1.GroupGetReq, mcpapiv1.GroupGetResp] {
	return func(ctx context.Context, req mcpapiv1.GroupGetReq) (mcpapiv1.GroupGetResp, error) {
		return e.factory.service.Groups().Get(ctx, req)
	}
}

// List returns the endpoint of the group page read.
func (e *groupEndpoints) List() Endpoint[mcpapiv1.GroupListReq, mcpapiv1.GroupListResp] {
	return func(ctx context.Context, req mcpapiv1.GroupListReq) (mcpapiv1.GroupListResp, error) {
		return e.factory.service.Groups().List(ctx, req)
	}
}
