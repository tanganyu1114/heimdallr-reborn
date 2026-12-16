package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
)

// groupReader reads the groups of the inventory.
type groupReader struct {
	owner *storeFactory
}

// Get reads one group by identifier.
func (r *groupReader) Get(ctx context.Context, opts *apiv1.IDOptions) (*apiv1.Group, error) {
	return fetch(ctx, r.owner.clients, func(c svcclientv1.Factory) (*apiv1.Group, error) {
		return c.Groups().Get(opts)
	})
}

// List reads one page of groups.
func (r *groupReader) List(ctx context.Context, opts *apiv1.ListOptions) (*apiv1.GroupList, error) {
	return fetch(ctx, r.owner.clients, func(c svcclientv1.Factory) (*apiv1.GroupList, error) {
		return c.Groups().List(opts)
	})
}
