package local

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"
)

// webServerBinCMDAccess runs binary commands on web servers.
type webServerBinCMDAccess struct {
	owner *storeFactory
}

// Exec runs one binary command on one web server and returns its output.
func (a *webServerBinCMDAccess) Exec(
	ctx context.Context, req *apiv1.WebServerBinCMDExecRequest,
) (*apiv1.WebServerBinCMDExecResponse, error) {
	return fetch(ctx, a.owner.clients, func(c svcclientv1.Factory) (*apiv1.WebServerBinCMDExecResponse, error) {
		return c.WebServerBinCMDs().Exec(req)
	})
}
