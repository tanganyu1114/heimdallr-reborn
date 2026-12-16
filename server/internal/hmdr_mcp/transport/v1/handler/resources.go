package handler

import (
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	decoderv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/decoder"
	encoderv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/encoder"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The assemblers of the resource handlers.
//
// A resource answers the same projection as the read tool of its domain, so
// the assemblers share the endpoints of the tools.

// AgentsResource assembles the handler of the agent inventory resource.
func AgentsResource(eps epv1.EndpointsFactory) mcp.ResourceHandler {
	return NewResource(eps.AgentInfos().Get(),
		decoderv1.NewAgentsResourceDecoder(), encoderv1.NewAgentsResourceEncoder())
}

// GroupsResource assembles the handler of the group inventory resource.
func GroupsResource(eps epv1.EndpointsFactory) mcp.ResourceHandler {
	return NewResource(eps.Groups().List(),
		decoderv1.NewGroupsResourceDecoder(), encoderv1.NewGroupsResourceEncoder())
}

// HostsResource assembles the handler of the host inventory resource.
func HostsResource(eps epv1.EndpointsFactory) mcp.ResourceHandler {
	return NewResource(eps.Hosts().List(),
		decoderv1.NewHostsResourceDecoder(), encoderv1.NewHostsResourceEncoder())
}

// WebServersResource assembles the handler of the web server tree resource.
func WebServersResource(eps epv1.EndpointsFactory) mcp.ResourceHandler {
	return NewResource(eps.WebServerConfigs().GetOptions(),
		decoderv1.NewWebServersResourceDecoder(), encoderv1.NewWebServersResourceEncoder())
}
