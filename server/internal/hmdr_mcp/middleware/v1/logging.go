package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"

	methodlogv1 "github.com/ClessLi/component-base/pkg/methodlog/v1"
)

// LoggingMiddleware logs every method of the service.
//
// One line per call carries the tool name, a summary of the request and the
// answer without the credential and without the large payloads, the duration
// added by methodlog and the failure of the call. MCP has no transport level
// peer metadata, so no field extractor is installed: the request and the key
// fields of the answer are the useful context. Request fields are prefixed
// with req_ and answer fields with resp_, so the direction of every value is
// clear in the log line.
func LoggingMiddleware(opts ...methodlogv1.Option) Middleware {
	return func(service svcv1.Factory) svcv1.Factory {
		return &loggingServiceFactory{service: service, opts: opts}
	}
}

// loggingServiceFactory wraps every domain service.
type loggingServiceFactory struct {
	service svcv1.Factory
	opts    []methodlogv1.Option
}

// AgentInfos returns the logged inventory service.
func (l *loggingServiceFactory) AgentInfos() svcv1.AgentInfoService {
	return &loggingAgentInfoService{service: l.service.AgentInfos(), opts: l.opts}
}

// Groups returns the logged group service.
func (l *loggingServiceFactory) Groups() svcv1.GroupService {
	return &loggingGroupService{service: l.service.Groups(), opts: l.opts}
}

// Hosts returns the logged host service.
func (l *loggingServiceFactory) Hosts() svcv1.HostService {
	return &loggingHostService{service: l.service.Hosts(), opts: l.opts}
}

// WebServerConfigs returns the logged web server configuration service.
func (l *loggingServiceFactory) WebServerConfigs() svcv1.WebServerConfigService {
	return &loggingWebServerConfigService{service: l.service.WebServerConfigs(), opts: l.opts}
}

// WebServerStatistics returns the logged web server statistics service.
func (l *loggingServiceFactory) WebServerStatistics() svcv1.WebServerStatisticsService {
	return &loggingWebServerStatisticsService{service: l.service.WebServerStatistics(), opts: l.opts}
}

// WebServerBinCMDs returns the logged binary command service.
func (l *loggingServiceFactory) WebServerBinCMDs() svcv1.WebServerBinCMDService {
	return &loggingWebServerBinCMDService{service: l.service.WebServerBinCMDs(), opts: l.opts}
}

// logged runs one service method through the methodlog builder.
//
// The infos builder receives the answer of the method and runs after the call,
// so a tool can log the key fields of its answer next to the request.
func logged[Req, Resp any](
	ctx context.Context,
	tool string,
	infos func(Resp) []interface{},
	method func(context.Context, Req) (Resp, error),
	req Req,
	opts []methodlogv1.Option,
) (Resp, error) {
	var resp Resp
	err := methodlogv1.New(ctx, method, opts...).
		Action(func(call func(context.Context, Req) (Resp, error)) error {
			var callErr error
			resp, callErr = call(ctx, req)
			return callErr
		}).
		AddInfos(func() []interface{} {
			return append([]interface{}{"tool", tool}, infos(resp)...)
		}).
		ResultWithError(func(err error) string {
			if err != nil {
				return tool + " failed"
			}
			return tool + " succeeded"
		}).
		Do()
	return resp, err
}

// loggingAgentInfoService logs the inventory tool.
type loggingAgentInfoService struct {
	service svcv1.AgentInfoService
	opts    []methodlogv1.Option
}

// Get logs the inventory read.
func (l *loggingAgentInfoService) Get(
	ctx context.Context, req mcpapiv1.AgentInfoGetReq,
) (mcpapiv1.AgentInventory, error) {
	return logged(ctx, mcpapiv1.ToolAgentInfoGet, func(mcpapiv1.AgentInventory) []interface{} {
		return nil
	}, l.service.Get, req, l.opts)
}

// loggingGroupService logs the group tools.
type loggingGroupService struct {
	service svcv1.GroupService
	opts    []methodlogv1.Option
}

// Get logs the group read.
func (l *loggingGroupService) Get(
	ctx context.Context, req mcpapiv1.GroupGetReq,
) (mcpapiv1.GroupGetResp, error) {
	return logged(ctx, mcpapiv1.ToolGroupGet, func(mcpapiv1.GroupGetResp) []interface{} {
		return []interface{}{"req_group_id", req.ID}
	}, l.service.Get, req, l.opts)
}

// List logs the group page read.
func (l *loggingGroupService) List(
	ctx context.Context, req mcpapiv1.GroupListReq,
) (mcpapiv1.GroupListResp, error) {
	return logged(ctx, mcpapiv1.ToolGroupList, func(mcpapiv1.GroupListResp) []interface{} {
		return []interface{}{"req_page", req.Page, "req_page_size", req.PageSize}
	}, l.service.List, req, l.opts)
}

// loggingHostService logs the host tools.
type loggingHostService struct {
	service svcv1.HostService
	opts    []methodlogv1.Option
}

// Get logs the host read.
func (l *loggingHostService) Get(
	ctx context.Context, req mcpapiv1.HostGetReq,
) (mcpapiv1.HostGetResp, error) {
	return logged(ctx, mcpapiv1.ToolHostGet, func(mcpapiv1.HostGetResp) []interface{} {
		return []interface{}{"req_host_id", req.ID}
	}, l.service.Get, req, l.opts)
}

// List logs the host page read.
func (l *loggingHostService) List(
	ctx context.Context, req mcpapiv1.HostListReq,
) (mcpapiv1.HostListResp, error) {
	return logged(ctx, mcpapiv1.ToolHostList, func(mcpapiv1.HostListResp) []interface{} {
		return []interface{}{"req_page", req.Page, "req_page_size", req.PageSize}
	}, l.service.List, req, l.opts)
}
