package encoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewBinCMDExecEncoder encodes the answer of the binary command tool.
func NewBinCMDExecEncoder() mcptransportv1.Encoder[mcpapiv1.BinCMDExecResp, wirev1.BinCMDExecResponse] {
	return func(_ context.Context, resp mcpapiv1.BinCMDExecResp) (wirev1.BinCMDExecResponse, error) {
		return wirev1.BinCMDExecResponse{
			Successful: resp.Successful,
			Stdout:     resp.Stdout,
			Stderr:     resp.Stderr,
		}, nil
	}
}
