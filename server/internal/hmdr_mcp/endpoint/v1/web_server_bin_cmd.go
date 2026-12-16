package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// webServerBinCMDExecuteEndpoints runs binary commands on the web servers.
type webServerBinCMDExecuteEndpoints struct {
	factory *endpointsFactory
}

// Execute returns the endpoint of the binary command tool.
func (e *webServerBinCMDExecuteEndpoints) Execute() Endpoint[mcpapiv1.BinCMDExecReq, mcpapiv1.BinCMDExecResp] {
	return func(ctx context.Context, req mcpapiv1.BinCMDExecReq) (mcpapiv1.BinCMDExecResp, error) {
		return e.factory.service.WebServerBinCMDs().Exec(ctx, req)
	}
}
