package encoder

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewAgentsResourceEncoder renders the agent inventory as the agents resource.
func NewAgentsResourceEncoder() mcptransportv1.Encoder[mcpapiv1.AgentInventory, *mcp.ReadResourceResult] {
	return EncodeJSONResource[mcpapiv1.AgentInventory, wirev1.AgentInfoGetResponse](
		wirev1.AgentsResourceURI, agentInventoryResponse)
}

// NewGroupsResourceEncoder renders the groups of the inventory as the groups
// resource.
func NewGroupsResourceEncoder() mcptransportv1.Encoder[mcpapiv1.GroupListResp, *mcp.ReadResourceResult] {
	return EncodeJSONResource[mcpapiv1.GroupListResp, wirev1.GroupListResponse](
		wirev1.GroupsResourceURI, groupPageResponse)
}

// NewHostsResourceEncoder renders the hosts of the inventory as the hosts
// resource.
func NewHostsResourceEncoder() mcptransportv1.Encoder[mcpapiv1.HostListResp, *mcp.ReadResourceResult] {
	return EncodeJSONResource[mcpapiv1.HostListResp, wirev1.HostListResponse](
		wirev1.HostsResourceURI, hostPageResponse)
}

// NewWebServersResourceEncoder renders the web server tree as the web servers
// resource.
func NewWebServersResourceEncoder() mcptransportv1.Encoder[mcpapiv1.GetOptionsResp, *mcp.ReadResourceResult] {
	return EncodeJSONResource[mcpapiv1.GetOptionsResp, wirev1.GetOptionsResponse](
		wirev1.WebServersResourceURI, webServerTreeResponse)
}
