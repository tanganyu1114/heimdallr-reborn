package wire

// AgentInfoGetRequest carries no argument: the inventory tool reads the whole
// fleet at once.
type AgentInfoGetRequest struct{}

// AgentInfoGetResponse is the inventory of the fleet.
type AgentInfoGetResponse struct {
	Groups []GroupInfoView `json:"groups" jsonschema:"every group with its hosts and the facts each agent reported\n\n中文：每个分组及其主机，以及各 agent 上报的运行信息"`
}
