package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// hostEndpoints serves the hosts of the inventory.
type hostEndpoints struct {
	factory *endpointsFactory
}

// Get returns the endpoint of the single host read.
func (e *hostEndpoints) Get() Endpoint[mcpapiv1.HostGetReq, mcpapiv1.HostGetResp] {
	return func(ctx context.Context, req mcpapiv1.HostGetReq) (mcpapiv1.HostGetResp, error) {
		return e.factory.service.Hosts().Get(ctx, req)
	}
}

// List returns the endpoint of the host page read.
func (e *hostEndpoints) List() Endpoint[mcpapiv1.HostListReq, mcpapiv1.HostListResp] {
	return func(ctx context.Context, req mcpapiv1.HostListReq) (mcpapiv1.HostListResp, error) {
		return e.factory.service.Hosts().List(ctx, req)
	}
}
