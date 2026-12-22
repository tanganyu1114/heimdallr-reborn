// Package v1 is the service layer of the Heimdallr MCP service.
//
// It owns the rules of the service: the credential and the confirmation a
// caller must present, the projection of the store records onto the contract
// types and the normalization of the tool arguments. The request and answer
// types themselves are the wire contract of the MCP surface and live in the
// api/heimdallr_mcp/v1 package. It talks to the store layer only and never
// reaches the Heimdallr backend directly.
package v1

//go:generate mockgen -self_package=github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1 -destination=mock_service.go -package=v1 github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1 Factory,AgentInfoService,GroupService,HostService,WebServerConfigService,WebServerStatisticsService,WebServerBinCMDService

import (
	"context"
	"strings"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
)

// Factory grants access to the service of every domain.
type Factory interface {
	AgentInfos() AgentInfoService
	Groups() GroupService
	Hosts() HostService
	WebServerConfigs() WebServerConfigService
	WebServerStatistics() WebServerStatisticsService
	WebServerBinCMDs() WebServerBinCMDService
}

// AgentInfoService serves the agent inventory.
type AgentInfoService interface {
	Get(ctx context.Context, req mcpapiv1.AgentInfoGetReq) (mcpapiv1.AgentInventory, error)
}

// GroupService serves the groups of the inventory.
type GroupService interface {
	Get(ctx context.Context, req mcpapiv1.GroupGetReq) (mcpapiv1.GroupGetResp, error)
	List(ctx context.Context, req mcpapiv1.GroupListReq) (mcpapiv1.GroupListResp, error)
}

// HostService serves the hosts of the inventory.
type HostService interface {
	Get(ctx context.Context, req mcpapiv1.HostGetReq) (mcpapiv1.HostGetResp, error)
	List(ctx context.Context, req mcpapiv1.HostListReq) (mcpapiv1.HostListResp, error)
}

// WebServerConfigService serves the nginx configuration of the web servers.
type WebServerConfigService interface {
	GetOptions(ctx context.Context, req mcpapiv1.GetOptionsReq) (mcpapiv1.GetOptionsResp, error)
	GetConfigTextLines(ctx context.Context, req mcpapiv1.GetConfigTextLinesReq) (mcpapiv1.TextLinesResp, error)
	GetContextTextLines(ctx context.Context, req mcpapiv1.GetContextTextLinesReq) (mcpapiv1.TextLinesResp, error)
	GetConfig(ctx context.Context, req mcpapiv1.GetConfigReq) (mcpapiv1.GetConfigResp, error)
	GetIncludedConfigs(ctx context.Context, req mcpapiv1.GetIncludedConfigsReq) (mcpapiv1.IncludedConfigsResp, error)
	SearchContextPositions(
		ctx context.Context, req mcpapiv1.SearchContextPositionsReq,
	) (mcpapiv1.SearchContextPositionsResp, error)

	InsertWithClone(ctx context.Context, req mcpapiv1.InsertWithCloneReq) (mcpapiv1.WriteResp, error)
	InsertWithNew(ctx context.Context, req mcpapiv1.InsertWithNewReq) (mcpapiv1.WriteResp, error)
	Remove(ctx context.Context, req mcpapiv1.RemoveReq) (mcpapiv1.WriteResp, error)
	UpdateConfig(ctx context.Context, req mcpapiv1.UpdateConfigReq) (mcpapiv1.WriteResp, error)
	ModifyContextValue(ctx context.Context, req mcpapiv1.ModifyContextValueReq) (mcpapiv1.WriteResp, error)
	ModifyWithClone(ctx context.Context, req mcpapiv1.ModifyWithCloneReq) (mcpapiv1.WriteResp, error)
	ChangeContextEnabledState(ctx context.Context, req mcpapiv1.ChangeContextEnabledStateReq) (mcpapiv1.WriteResp, error)
	ModifyWithNew(ctx context.Context, req mcpapiv1.ModifyWithNewReq) (mcpapiv1.WriteResp, error)
	Move(ctx context.Context, req mcpapiv1.MoveReq) (mcpapiv1.WriteResp, error)
}

// WebServerStatisticsService serves the proxied services of the web servers.
type WebServerStatisticsService interface {
	GetProxyServiceInfo(ctx context.Context, req mcpapiv1.GetProxyServiceInfoReq) (mcpapiv1.ProxyServiceInfoResp, error)
	ConnectivityCheckOfProxyService(
		ctx context.Context, req mcpapiv1.ConnectivityCheckReq,
	) (mcpapiv1.ConnectivityCheckResp, error)
	ExportProxyServiceInfoToExcel(
		ctx context.Context, req mcpapiv1.ExportProxyServiceInfoReq,
	) (mcpapiv1.ExportProxyServiceInfoResp, error)
}

// WebServerBinCMDService runs binary commands on the web servers.
type WebServerBinCMDService interface {
	Exec(ctx context.Context, req mcpapiv1.BinCMDExecReq) (mcpapiv1.BinCMDExecResp, error)
}

// serviceOptions is the resolved construction input of a service factory.
type serviceOptions struct {
	requireConfirm bool
}

// Option customizes the construction of the service factory.
type Option func(*serviceOptions)

// WithRequireConfirm sets the confirmation gate the service enforces on the
// write tools.
//
// The switch is injected as a plain value instead of the method options
// aggregate: the service only needs to know whether a write must be confirmed,
// not the read and write allowlist the server assembly applies at registration
// time.
func WithRequireConfirm(requireConfirm bool) Option {
	return func(o *serviceOptions) {
		o.requireConfirm = requireConfirm
	}
}

// serviceFactory is the Factory implementation shared by every domain service.
type serviceFactory struct {
	store           storev1.Factory
	confirmRequired bool
}

// NewServiceFactory builds the service layer on top of the store layer.
func NewServiceFactory(store storev1.Factory, opts ...Option) Factory {
	resolved := &serviceOptions{requireConfirm: true}
	for _, opt := range opts {
		opt(resolved)
	}
	return &serviceFactory{store: store, confirmRequired: resolved.requireConfirm}
}

// AgentInfos returns the inventory service.
func (f *serviceFactory) AgentInfos() AgentInfoService {
	return &agentInfoService{factory: f}
}

// Groups returns the group service.
func (f *serviceFactory) Groups() GroupService {
	return &groupService{factory: f}
}

// Hosts returns the host service.
func (f *serviceFactory) Hosts() HostService {
	return &hostService{factory: f}
}

// WebServerConfigs returns the web server configuration service.
func (f *serviceFactory) WebServerConfigs() WebServerConfigService {
	return &webServerConfigService{factory: f}
}

// WebServerStatistics returns the web server statistics service.
func (f *serviceFactory) WebServerStatistics() WebServerStatisticsService {
	return &webServerStatisticsService{factory: f}
}

// WebServerBinCMDs returns the binary command service.
func (f *serviceFactory) WebServerBinCMDs() WebServerBinCMDService {
	return &webServerBinCMDService{factory: f}
}

// requireToken enforces the presence of a caller credential.
//
// The transport layer already refuses a call without a credential on the tool
// path and the receive middleware refuses it on the resource path; the check is
// repeated here because the service is the last place that can turn a missing
// credential into the documented error code instead of an unauthenticated
// outbound request. The credential may come from the request headers or from
// the session credential the elicitation sign-in bound in memory; either way
// it reaches this layer through the request context only.
func requireToken(ctx context.Context) error {
	_, err := token.Require(ctx)
	return err
}

// requireConfirm enforces the confirmation gate of the write tools.
//
// The gate is a deliberate speed bump: a write tool changes a live nginx
// configuration, and a model must state that it means to do so. The instruction
// travels as the cause of the coded error, for the same reason as in
// invalidArgument: only the cause can say how to repeat the call.
func (f *serviceFactory) requireConfirm(confirm bool) error {
	if !f.confirmRequired || confirm {
		return nil
	}
	return code.WrapC(
		errors.New("this tool changes the nginx configuration; repeat the call with confirm=true once the change is intended"),
		code.ErrConfirmRequired,
		"the tool changes a live configuration and was not confirmed")
}

// invalidArgument reports an argument the tool cannot act on.
//
// The external text of an error code is fixed by the error code document and
// cannot say which argument was wrong, so the reason is attached as the cause
// of the coded error: the transport layer publishes the messages of the whole
// chain and the model reads what to fix.
func invalidArgument(format string, args ...interface{}) error {
	return code.WrapC(errors.Errorf(format, args...), code.ErrInvalidArgument,
		"the tool arguments are invalid")
}

// requireGroupID validates the group of the target web server.
//
// TODO(target-id): zero is rejected, so a group_id=0 record cannot be targeted
// over MCP even though the HTTP binding accepts it. Relax this check (together
// with requireHostID, the wire contract, error messages, tests and skill docs)
// if zero-value group ids must be addressable through MCP.
func requireGroupID(groupID uint) error {
	if groupID == 0 {
		return invalidArgument(
			"the group id must be greater than 0, read group_id, host_id and server_name with web_server_config_get_options and repeat the call")
	}
	return nil
}

// requireHostID validates the host of the target web server.
//
// TODO(target-id): zero is rejected, so a host_id=0 record cannot be targeted
// over MCP even though the HTTP binding accepts it. Relax this check (together
// with requireGroupID, the wire contract, error messages, tests and skill docs)
// if zero-value host ids must be addressable through MCP.
func requireHostID(hostID uint) error {
	if hostID == 0 {
		return invalidArgument(
			"the host id must be greater than 0, read group_id, host_id and server_name with web_server_config_get_options and repeat the call")
	}
	return nil
}

// requireServerName validates the name of the target web server.
func requireServerName(serverName string) error {
	if strings.TrimSpace(serverName) == "" {
		return invalidArgument(
			"the web server name must not be empty, read group_id, host_id and server_name with web_server_config_get_options and repeat the call")
	}
	return nil
}

// requireWebServerTarget validates the three coordinates that identify the web
// server a targeted tool works on.
func requireWebServerTarget(groupID, hostID uint, serverName string) error {
	if err := requireGroupID(groupID); err != nil {
		return err
	}
	if err := requireHostID(hostID); err != nil {
		return err
	}
	return requireServerName(serverName)
}

// requireConfigName validates the configuration file a tool points at.
func requireConfigName(config string) error {
	if strings.TrimSpace(config) == "" {
		return invalidArgument(
			"the configuration file name must not be empty, use the read tools to list the configuration tree first")
	}
	return nil
}

// normalizePage clamps the pagination of the list tools.
func normalizePage(page, pageSize int) (int, int, error) {
	if page <= 0 {
		page = mcpapiv1.DefaultPage
	}
	if pageSize <= 0 {
		pageSize = mcpapiv1.DefaultPageSize
	}
	if pageSize > mcpapiv1.MaxPageSize {
		return 0, 0, invalidArgument("page_size %d: must not exceed %d", pageSize, mcpapiv1.MaxPageSize)
	}
	return page, pageSize, nil
}
