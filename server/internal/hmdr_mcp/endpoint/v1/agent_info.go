package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// agentInfoEndpoints serves the agent inventory.
type agentInfoEndpoints struct {
	factory *endpointsFactory
}

// Get returns the endpoint of the inventory tool.
func (e *agentInfoEndpoints) Get() Endpoint[mcpapiv1.AgentInfoGetReq, mcpapiv1.AgentInventory] {
	return func(ctx context.Context, req mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error) {
		return e.factory.service.AgentInfos().Get(ctx, req)
	}
}
