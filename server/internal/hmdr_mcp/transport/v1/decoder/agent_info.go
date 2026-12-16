package decoder

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// NewAgentInfoGetDecoder decodes the request of the agent inventory tool,
// which takes no argument.
func NewAgentInfoGetDecoder() mcptransportv1.Decoder[wirev1.AgentInfoGetRequest, mcpapiv1.AgentInfoGetReq] {
	return DecodeEmpty[wirev1.AgentInfoGetRequest](mcpapiv1.AgentInfoGetReq{})
}
