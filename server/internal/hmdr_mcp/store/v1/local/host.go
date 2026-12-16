package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
)

// hostReader reads the hosts of the inventory.
type hostReader struct {
	owner *storeFactory
}

// Get reads one host by identifier.
func (r *hostReader) Get(ctx context.Context, opts *apiv1.IDOptions) (*apiv1.Host, error) {
	return fetch(ctx, r.owner.clients, func(c svcclientv1.Factory) (*apiv1.Host, error) {
		return c.Hosts().Get(opts)
	})
}

// List reads one page of hosts.
func (r *hostReader) List(ctx context.Context, opts *apiv1.ListOptions) (*apiv1.HostList, error) {
	return fetch(ctx, r.owner.clients, func(c svcclientv1.Factory) (*apiv1.HostList, error) {
		return c.Hosts().List(opts)
	})
}
