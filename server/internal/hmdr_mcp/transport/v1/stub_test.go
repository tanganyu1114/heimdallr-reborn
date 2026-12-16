package v1

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
)

// The stubs the transport tests declare the service on.
//
// The declaration table mounts a handler without ever calling it, so the
// registrations and the schema they advertise can be inspected with no
// backend at all: every endpoint below is nil.

// stubEndpoints is an endpoint factory whose endpoints never run.
type stubEndpoints struct{}

// Compile-time check that stubEndpoints satisfies the endpoint contract.
var _ epv1.EndpointsFactory = stubEndpoints{}

// AgentInfos returns the inventory endpoints.
func (stubEndpoints) AgentInfos() epv1.AgentInfoEndpoints { return stubAgentInfos{} }

// Groups returns the group endpoints.
func (stubEndpoints) Groups() epv1.GroupEndpoints { return stubGroups{} }

// Hosts returns the host endpoints.
func (stubEndpoints) Hosts() epv1.HostEndpoints { return stubHosts{} }

// WebServerConfigs returns the configuration endpoints.
func (stubEndpoints) WebServerConfigs() epv1.WebServerConfigEndpoints { return stubConfigs{} }

// WebServerStatistics returns the statistics endpoints.
func (stubEndpoints) WebServerStatistics() epv1.WebServerStatisticsEndpoints {
	return stubStatistics{}
}

// WebServerBinCMDs returns the command endpoints.
func (stubEndpoints) WebServerBinCMDs() epv1.WebServerBinCMDExecuteEndpoints { return stubBinCMDs{} }

// stubFactory hands the transport the stub endpoints.
type stubFactory struct{}

// Compile-time check that stubFactory satisfies the factory contract.
var _ Factory = stubFactory{}

// Endpoints returns the stub endpoint factory.
func (stubFactory) Endpoints() epv1.EndpointsFactory { return stubEndpoints{} }

// stubAgentInfos declares the agent inventory endpoint.
type stubAgentInfos struct{}

// Get returns no endpoint.
func (stubAgentInfos) Get() epv1.Endpoint[mcpapiv1.AgentInfoGetReq, mcpapiv1.AgentInventory] {
	return nil
}

// stubGroups declares the group endpoints.
type stubGroups struct{}

// Get returns no endpoint.
func (stubGroups) Get() epv1.Endpoint[mcpapiv1.GroupGetReq, mcpapiv1.GroupGetResp] { return nil }

// List returns no endpoint.
func (stubGroups) List() epv1.Endpoint[mcpapiv1.GroupListReq, mcpapiv1.GroupListResp] { return nil }

// stubHosts declares the host endpoints.
type stubHosts struct{}

// Get returns no endpoint.
func (stubHosts) Get() epv1.Endpoint[mcpapiv1.HostGetReq, mcpapiv1.HostGetResp] { return nil }

// List returns no endpoint.
func (stubHosts) List() epv1.Endpoint[mcpapiv1.HostListReq, mcpapiv1.HostListResp] { return nil }

// stubConfigs declares the configuration endpoints.
type stubConfigs struct{}

// GetOptions returns no endpoint.
func (stubConfigs) GetOptions() epv1.Endpoint[mcpapiv1.GetOptionsReq, mcpapiv1.GetOptionsResp] {
	return nil
}

// GetConfigTextLines returns no endpoint.
func (stubConfigs) GetConfigTextLines() epv1.Endpoint[mcpapiv1.GetConfigTextLinesReq, mcpapiv1.TextLinesResp] {
	return nil
}

// GetContextTextLines returns no endpoint.
func (stubConfigs) GetContextTextLines() epv1.Endpoint[mcpapiv1.GetContextTextLinesReq, mcpapiv1.TextLinesResp] {
	return nil
}

// GetConfig returns no endpoint.
func (stubConfigs) GetConfig() epv1.Endpoint[mcpapiv1.GetConfigReq, mcpapiv1.GetConfigResp] {
	return nil
}

// GetIncludedConfigs returns no endpoint.
func (stubConfigs) GetIncludedConfigs() epv1.Endpoint[mcpapiv1.GetIncludedConfigsReq, mcpapiv1.IncludedConfigsResp] {
	return nil
}

// SearchContextPositions returns no endpoint.
func (stubConfigs) SearchContextPositions() epv1.Endpoint[mcpapiv1.SearchContextPositionsReq, mcpapiv1.SearchContextPositionsResp] {
	return nil
}

// InsertWithClone returns no endpoint.
func (stubConfigs) InsertWithClone() epv1.Endpoint[mcpapiv1.InsertWithCloneReq, mcpapiv1.WriteResp] {
	return nil
}

// InsertWithNew returns no endpoint.
func (stubConfigs) InsertWithNew() epv1.Endpoint[mcpapiv1.InsertWithNewReq, mcpapiv1.WriteResp] {
	return nil
}

// Remove returns no endpoint.
func (stubConfigs) Remove() epv1.Endpoint[mcpapiv1.RemoveReq, mcpapiv1.WriteResp] { return nil }

// UpdateConfig returns no endpoint.
func (stubConfigs) UpdateConfig() epv1.Endpoint[mcpapiv1.UpdateConfigReq, mcpapiv1.WriteResp] {
	return nil
}

// ModifyContextValue returns no endpoint.
func (stubConfigs) ModifyContextValue() epv1.Endpoint[mcpapiv1.ModifyContextValueReq, mcpapiv1.WriteResp] {
	return nil
}

// ModifyWithClone returns no endpoint.
func (stubConfigs) ModifyWithClone() epv1.Endpoint[mcpapiv1.ModifyWithCloneReq, mcpapiv1.WriteResp] {
	return nil
}

// ChangeContextEnabledState returns no endpoint.
func (stubConfigs) ChangeContextEnabledState() epv1.Endpoint[mcpapiv1.ChangeContextEnabledStateReq, mcpapiv1.WriteResp] {
	return nil
}

// ModifyWithNew returns no endpoint.
func (stubConfigs) ModifyWithNew() epv1.Endpoint[mcpapiv1.ModifyWithNewReq, mcpapiv1.WriteResp] {
	return nil
}

// Move returns no endpoint.
func (stubConfigs) Move() epv1.Endpoint[mcpapiv1.MoveReq, mcpapiv1.WriteResp] { return nil }

// stubStatistics declares the statistics endpoints.
type stubStatistics struct{}

// GetProxyServiceInfo returns no endpoint.
func (stubStatistics) GetProxyServiceInfo() epv1.Endpoint[mcpapiv1.GetProxyServiceInfoReq, mcpapiv1.ProxyServiceInfoResp] {
	return nil
}

// ConnectivityCheckOfProxyService returns no endpoint.
func (stubStatistics) ConnectivityCheckOfProxyService() epv1.Endpoint[mcpapiv1.ConnectivityCheckReq, mcpapiv1.ConnectivityCheckResp] {
	return nil
}

// ExportProxyServiceInfoToExcel returns no endpoint.
func (stubStatistics) ExportProxyServiceInfoToExcel() epv1.Endpoint[mcpapiv1.ExportProxyServiceInfoReq, mcpapiv1.ExportProxyServiceInfoResp] {
	return nil
}

// stubBinCMDs declares the command endpoints.
type stubBinCMDs struct{}

// Execute returns no endpoint.
func (stubBinCMDs) Execute() epv1.Endpoint[mcpapiv1.BinCMDExecReq, mcpapiv1.BinCMDExecResp] {
	return nil
}
