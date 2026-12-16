package decoder

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewAgentsResourceDecoder decodes the agent inventory resource read.
func NewAgentsResourceDecoder() mcptransportv1.Decoder[*mcp.ReadResourceRequest, mcpapiv1.AgentInfoGetReq] {
	return DecodeResource(mcpapiv1.AgentInfoGetReq{})
}

// NewGroupsResourceDecoder decodes the groups resource read.
//
// A resource takes no argument, so it always reads the first page of the
// inventory, large enough for a normal fleet.
func NewGroupsResourceDecoder() mcptransportv1.Decoder[*mcp.ReadResourceRequest, mcpapiv1.GroupListReq] {
	return DecodeResource(mcpapiv1.GroupListReq{Page: 1, PageSize: wirev1.ResourcePageSize})
}

// NewHostsResourceDecoder decodes the hosts resource read.
func NewHostsResourceDecoder() mcptransportv1.Decoder[*mcp.ReadResourceRequest, mcpapiv1.HostListReq] {
	return DecodeResource(mcpapiv1.HostListReq{Page: 1, PageSize: wirev1.ResourcePageSize})
}

// NewWebServersResourceDecoder decodes the web server tree resource read.
func NewWebServersResourceDecoder() mcptransportv1.Decoder[*mcp.ReadResourceRequest, mcpapiv1.GetOptionsReq] {
	return DecodeResource(mcpapiv1.GetOptionsReq{})
}
