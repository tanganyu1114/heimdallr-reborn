package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// agentInfoService serves the agent inventory.
type agentInfoService struct {
	factory *serviceFactory
}

// Get reads the whole agent inventory.
func (s *agentInfoService) Get(
	ctx context.Context, _ mcpapiv1.AgentInfoGetReq,
) (mcpapiv1.AgentInventory, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.AgentInventory{}, err
	}
	groups, err := s.factory.store.AgentInfos().Get(ctx)
	if err != nil {
		return mcpapiv1.AgentInventory{}, err
	}
	return mcpapiv1.AgentInventory{Groups: NewGroupInfosView(groups)}, nil
}
