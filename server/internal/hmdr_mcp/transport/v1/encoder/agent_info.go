package encoder

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
)

// agentInventoryResponse converts the inventory to its wire form.
func agentInventoryResponse(resp mcpapiv1.AgentInventory) wirev1.AgentInfoGetResponse {
	groups := make([]wirev1.GroupInfoView, 0, len(resp.Groups))
	for _, group := range resp.Groups {
		groups = append(groups, agentGroupView(group))
	}
	return wirev1.AgentInfoGetResponse{Groups: groups}
}

// agentGroupView converts one group of the fleet to its wire form.
func agentGroupView(group mcpapiv1.GroupInfoView) wirev1.GroupInfoView {
	hosts := make([]wirev1.HostInfoView, 0, len(group.Hosts))
	for _, host := range group.Hosts {
		hosts = append(hosts, agentHostView(host))
	}
	return wirev1.GroupInfoView{Name: group.Name, Hosts: hosts}
}

// agentHostView converts one host of the fleet to its wire form.
func agentHostView(host mcpapiv1.HostInfoView) wirev1.HostInfoView {
	return wirev1.HostInfoView{
		Name:        host.Name,
		IPAddr:      host.IPAddr,
		Description: host.Description,
		Status:      host.Status,
		Agent:       agentFactsView(host.Agent),
	}
}

// agentFactsView converts the last report of one agent to its wire form.
func agentFactsView(facts mcpapiv1.AgentInfoView) wirev1.AgentInfoView {
	webServers := make([]wirev1.WebServerStatusView, 0, len(facts.WebServers))
	for _, webServer := range facts.WebServers {
		webServers = append(webServers, wirev1.WebServerStatusView{
			Name:    webServer.Name,
			Status:  webServer.Status,
			Version: webServer.Version,
		})
	}
	return wirev1.AgentInfoView{
		OS:             facts.OS,
		Time:           facts.Time,
		CPU:            facts.CPU,
		Mem:            facts.Mem,
		Disk:           facts.Disk,
		WebServers:     webServers,
		BifrostVersion: facts.BifrostVersion,
	}
}

// NewAgentInfoGetEncoder encodes the answer of the agent inventory tool.
func NewAgentInfoGetEncoder() mcptransportv1.Encoder[mcpapiv1.AgentInventory, wirev1.AgentInfoGetResponse] {
	return func(_ context.Context, resp mcpapiv1.AgentInventory) (wirev1.AgentInfoGetResponse, error) {
		return agentInventoryResponse(resp), nil
	}
}
