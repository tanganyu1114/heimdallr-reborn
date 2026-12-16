package wire

// AgentInfoGetRequest carries no argument: the inventory tool reads the whole
// fleet at once.
type AgentInfoGetRequest struct{}

// AgentInfoGetResponse is the inventory of the fleet.
type AgentInfoGetResponse struct {
	Groups []GroupInfoView `json:"groups" jsonschema:"every group with its hosts and the facts each agent reported"`
}
