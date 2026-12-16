package decoder

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewBinCMDExecDecoder decodes the request of the binary command tool.
func NewBinCMDExecDecoder() mcptransportv1.Decoder[wirev1.BinCMDExecRequest, mcpapiv1.BinCMDExecReq] {
	return func(_ context.Context, req wirev1.BinCMDExecRequest) (mcpapiv1.BinCMDExecReq, error) {
		return mcpapiv1.BinCMDExecReq{
			Options: apiv1.WebServerBinCMDExecRequest{
				WebServerOptions: webServerOptions(req.WebServerTarget),
				Args:             req.Args,
			},
			Confirm: req.Confirm,
		}, nil
	}
}
