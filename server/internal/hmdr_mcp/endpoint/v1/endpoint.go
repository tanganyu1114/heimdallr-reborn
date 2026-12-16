// Package v1 is the endpoint layer of the Heimdallr MCP service.
//
// It is the thinnest layer of the service: one endpoint per business entry
// point, forwarding the domain request to the service and the domain answer
// back. It holds no logic of its own; anything that needs a decision belongs to
// the service layer.
package v1

//go:generate mockgen -self_package=github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1 -destination=mock_endpoint.go -package=v1 github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1 EndpointsFactory,AgentInfoEndpoints,GroupEndpoints,HostEndpoints,WebServerConfigEndpoints,WebServerStatisticsEndpoints,WebServerBinCMDExecuteEndpoints

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"

	mcpep "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/endpoint/v1"
)

// Endpoint is one business entry point of the service.
//
// It is an alias of the endpoint of the framework, so an endpoint of this
// package is the value the transport layer hands to the SDK adapter as is.
type Endpoint[DomainReq, DomainResp any] = mcpep.Endpoint[DomainReq, DomainResp]

// EndpointsFactory grants access to the endpoint of every domain.
type EndpointsFactory interface {
	AgentInfos() AgentInfoEndpoints
	Groups() GroupEndpoints
	Hosts() HostEndpoints
	WebServerConfigs() WebServerConfigEndpoints
	WebServerStatistics() WebServerStatisticsEndpoints
	WebServerBinCMDs() WebServerBinCMDExecuteEndpoints
}

// AgentInfoEndpoints serves the agent inventory.
type AgentInfoEndpoints interface {
	Get() Endpoint[mcpapiv1.AgentInfoGetReq, mcpapiv1.AgentInventory]
}

// GroupEndpoints serves the groups of the inventory.
type GroupEndpoints interface {
	Get() Endpoint[mcpapiv1.GroupGetReq, mcpapiv1.GroupGetResp]
	List() Endpoint[mcpapiv1.GroupListReq, mcpapiv1.GroupListResp]
}

// HostEndpoints serves the hosts of the inventory.
type HostEndpoints interface {
	Get() Endpoint[mcpapiv1.HostGetReq, mcpapiv1.HostGetResp]
	List() Endpoint[mcpapiv1.HostListReq, mcpapiv1.HostListResp]
}

// WebServerConfigEndpoints serves the nginx configuration of the web servers.
type WebServerConfigEndpoints interface {
	GetOptions() Endpoint[mcpapiv1.GetOptionsReq, mcpapiv1.GetOptionsResp]
	GetConfigTextLines() Endpoint[mcpapiv1.GetConfigTextLinesReq, mcpapiv1.TextLinesResp]
	GetContextTextLines() Endpoint[mcpapiv1.GetContextTextLinesReq, mcpapiv1.TextLinesResp]
	GetConfig() Endpoint[mcpapiv1.GetConfigReq, mcpapiv1.GetConfigResp]
	GetIncludedConfigs() Endpoint[mcpapiv1.GetIncludedConfigsReq, mcpapiv1.IncludedConfigsResp]
	SearchContextPositions() Endpoint[mcpapiv1.SearchContextPositionsReq, mcpapiv1.SearchContextPositionsResp]

	InsertWithClone() Endpoint[mcpapiv1.InsertWithCloneReq, mcpapiv1.WriteResp]
	InsertWithNew() Endpoint[mcpapiv1.InsertWithNewReq, mcpapiv1.WriteResp]
	Remove() Endpoint[mcpapiv1.RemoveReq, mcpapiv1.WriteResp]
	UpdateConfig() Endpoint[mcpapiv1.UpdateConfigReq, mcpapiv1.WriteResp]
	ModifyContextValue() Endpoint[mcpapiv1.ModifyContextValueReq, mcpapiv1.WriteResp]
	ModifyWithClone() Endpoint[mcpapiv1.ModifyWithCloneReq, mcpapiv1.WriteResp]
	ChangeContextEnabledState() Endpoint[mcpapiv1.ChangeContextEnabledStateReq, mcpapiv1.WriteResp]
	ModifyWithNew() Endpoint[mcpapiv1.ModifyWithNewReq, mcpapiv1.WriteResp]
	Move() Endpoint[mcpapiv1.MoveReq, mcpapiv1.WriteResp]
}

// WebServerStatisticsEndpoints serves the proxied services of the web servers.
type WebServerStatisticsEndpoints interface {
	GetProxyServiceInfo() Endpoint[mcpapiv1.GetProxyServiceInfoReq, mcpapiv1.ProxyServiceInfoResp]
	ConnectivityCheckOfProxyService() Endpoint[mcpapiv1.ConnectivityCheckReq, mcpapiv1.ConnectivityCheckResp]
	ExportProxyServiceInfoToExcel() Endpoint[mcpapiv1.ExportProxyServiceInfoReq, mcpapiv1.ExportProxyServiceInfoResp]
}

// WebServerBinCMDExecuteEndpoints runs binary commands on the web servers.
type WebServerBinCMDExecuteEndpoints interface {
	Execute() Endpoint[mcpapiv1.BinCMDExecReq, mcpapiv1.BinCMDExecResp]
}

// endpointsFactory is the EndpointsFactory implementation shared by every
// domain endpoint.
type endpointsFactory struct {
	service svcv1.Factory
}

// NewEndpoints builds the endpoint layer on top of the service layer.
func NewEndpoints(service svcv1.Factory) EndpointsFactory {
	return &endpointsFactory{service: service}
}

// AgentInfos returns the inventory endpoints.
func (f *endpointsFactory) AgentInfos() AgentInfoEndpoints {
	return &agentInfoEndpoints{factory: f}
}

// Groups returns the group endpoints.
func (f *endpointsFactory) Groups() GroupEndpoints {
	return &groupEndpoints{factory: f}
}

// Hosts returns the host endpoints.
func (f *endpointsFactory) Hosts() HostEndpoints {
	return &hostEndpoints{factory: f}
}

// WebServerConfigs returns the web server configuration endpoints.
func (f *endpointsFactory) WebServerConfigs() WebServerConfigEndpoints {
	return &webServerConfigEndpoints{factory: f}
}

// WebServerStatistics returns the web server statistics endpoints.
func (f *endpointsFactory) WebServerStatistics() WebServerStatisticsEndpoints {
	return &webServerStatisticsEndpoints{factory: f}
}

// WebServerBinCMDs returns the binary command endpoints.
func (f *endpointsFactory) WebServerBinCMDs() WebServerBinCMDExecuteEndpoints {
	return &webServerBinCMDExecuteEndpoints{factory: f}
}
