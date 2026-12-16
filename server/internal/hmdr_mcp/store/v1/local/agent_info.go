package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
)

// agentInfoReader reads the agent inventory of the installation.
type agentInfoReader struct {
	owner *storeFactory
}

// Get reads the whole agent inventory in one call.
func (r *agentInfoReader) Get(ctx context.Context) ([]apiv1.GroupInfo, error) {
	return fetch(ctx, r.owner.clients, func(c svcclientv1.Factory) ([]apiv1.GroupInfo, error) {
		return c.AgentInfos().Get()
	})
}
