package handler

import (
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	decoderv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/decoder"
	encoderv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/encoder"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The assemblers of the tool handlers.
//
// One function per tool pairs the endpoint the tool calls with the decoder of
// its arguments and the encoder of its answer. The declaration table of the
// transport names them, so adding a tool costs one entry there and one
// function here instead of a factory interface, a mock and a delegate per
// layer.
//
// The assembly runs once, while the transport declares the registrations, so
// the SDK receives a stable handler per method.

// AgentInfoGet assembles the handler of the agent inventory tool.
func AgentInfoGet(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.AgentInfoGetRequest, wirev1.AgentInfoGetResponse] {
	return NewTool(eps.AgentInfos().Get(),
		decoderv1.NewAgentInfoGetDecoder(), encoderv1.NewAgentInfoGetEncoder())
}

// GroupGet assembles the handler of the single group read.
func GroupGet(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GroupGetRequest, wirev1.GroupGetResponse] {
	return NewTool(eps.Groups().Get(),
		decoderv1.NewGroupGetDecoder(), encoderv1.NewGroupGetEncoder())
}

// GroupList assembles the handler of the group page read.
func GroupList(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GroupListRequest, wirev1.GroupListResponse] {
	return NewTool(eps.Groups().List(),
		decoderv1.NewGroupListDecoder(), encoderv1.NewGroupListEncoder())
}

// HostGet assembles the handler of the single host read.
func HostGet(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.HostGetRequest, wirev1.HostGetResponse] {
	return NewTool(eps.Hosts().Get(),
		decoderv1.NewHostGetDecoder(), encoderv1.NewHostGetEncoder())
}

// HostList assembles the handler of the host page read.
func HostList(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.HostListRequest, wirev1.HostListResponse] {
	return NewTool(eps.Hosts().List(),
		decoderv1.NewHostListDecoder(), encoderv1.NewHostListEncoder())
}

// WebServerConfigGetOptions assembles the handler of the web server tree read.
func WebServerConfigGetOptions(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetOptionsRequest, wirev1.GetOptionsResponse] {
	return NewTool(eps.WebServerConfigs().GetOptions(),
		decoderv1.NewGetOptionsDecoder(), encoderv1.NewGetOptionsEncoder())
}

// WebServerConfigGetTextLines assembles the handler of the whole-configuration
// text read.
func WebServerConfigGetTextLines(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetTextLinesRequest, wirev1.TextLinesResponse] {
	return NewTool(eps.WebServerConfigs().GetConfigTextLines(),
		decoderv1.NewGetTextLinesDecoder(), encoderv1.NewTextLinesEncoder())
}

// WebServerConfigGetContextTextLines assembles the handler of the
// one-context text read.
func WebServerConfigGetContextTextLines(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetContextTextLinesRequest, wirev1.TextLinesResponse] {
	return NewTool(eps.WebServerConfigs().GetContextTextLines(),
		decoderv1.NewGetContextTextLinesDecoder(), encoderv1.NewTextLinesEncoder())
}

// WebServerConfigGet assembles the handler of the parsed-configuration read.
func WebServerConfigGet(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetConfigRequest, wirev1.GetConfigResponse] {
	return NewTool(eps.WebServerConfigs().GetConfig(),
		decoderv1.NewGetConfigDecoder(), encoderv1.NewGetConfigEncoder())
}

// WebServerConfigGetIncluded assembles the handler of the include lookup.
func WebServerConfigGetIncluded(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetIncludedRequest, wirev1.IncludedResponse] {
	return NewTool(eps.WebServerConfigs().GetIncludedConfigs(),
		decoderv1.NewGetIncludedDecoder(), encoderv1.NewGetIncludedEncoder())
}

// WebServerConfigSearchContextPositions assembles the handler of the position
// search.
func WebServerConfigSearchContextPositions(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.SearchContextPositionsRequest, wirev1.SearchContextPositionsResponse] {
	return NewTool(eps.WebServerConfigs().SearchContextPositions(),
		decoderv1.NewSearchContextPositionsDecoder(), encoderv1.NewSearchContextPositionsEncoder())
}

// WebServerStatisticsGetProxyServiceInfo assembles the handler of the
// proxied-services read.
func WebServerStatisticsGetProxyServiceInfo(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.GetProxyServiceInfoRequest, wirev1.ProxyServiceInfoResponse] {
	return NewTool(eps.WebServerStatistics().GetProxyServiceInfo(),
		decoderv1.NewGetProxyServiceInfoDecoder(), encoderv1.NewGetProxyServiceInfoEncoder())
}

// WebServerStatisticsConnectivityCheck assembles the handler of the
// connectivity probe.
func WebServerStatisticsConnectivityCheck(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ConnectivityCheckRequest, wirev1.ConnectivityCheckResponse] {
	return NewTool(eps.WebServerStatistics().ConnectivityCheckOfProxyService(),
		decoderv1.NewConnectivityCheckDecoder(), encoderv1.NewConnectivityCheckEncoder())
}

// WebServerStatisticsExportProxyServiceInfo assembles the handler of the
// workbook export.
func WebServerStatisticsExportProxyServiceInfo(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ExportProxyServiceInfoRequest, wirev1.ExportProxyServiceInfoResponse] {
	return NewTool(eps.WebServerStatistics().ExportProxyServiceInfoToExcel(),
		decoderv1.NewExportProxyServiceInfoDecoder(), encoderv1.NewExportProxyServiceInfoEncoder())
}

// WebServerConfigInsertWithClone assembles the handler of the clone-insert
// write.
func WebServerConfigInsertWithClone(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.InsertWithCloneRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().InsertWithClone(),
		decoderv1.NewInsertWithCloneDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigInsertWithNew assembles the handler of the new-context
// insert write.
func WebServerConfigInsertWithNew(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.InsertWithNewRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().InsertWithNew(),
		decoderv1.NewInsertWithNewDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigRemove assembles the handler of the context delete write.
func WebServerConfigRemove(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.RemoveRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().Remove(),
		decoderv1.NewRemoveDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigUpdateConfig assembles the handler of the whole-configuration
// write.
func WebServerConfigUpdateConfig(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.UpdateConfigRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().UpdateConfig(),
		decoderv1.NewUpdateConfigDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigModifyContextValue assembles the handler of the context-value
// rewrite write.
func WebServerConfigModifyContextValue(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ModifyContextValueRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().ModifyContextValue(),
		decoderv1.NewModifyContextValueDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigModifyWithClone assembles the handler of the clone-overwrite
// write.
func WebServerConfigModifyWithClone(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ModifyWithCloneRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().ModifyWithClone(),
		decoderv1.NewModifyWithCloneDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigChangeEnabledState assembles the handler of the
// enable/disable write.
func WebServerConfigChangeEnabledState(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ChangeEnabledStateRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().ChangeContextEnabledState(),
		decoderv1.NewChangeEnabledStateDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigModifyWithNew assembles the handler of the new-context
// overwrite write.
func WebServerConfigModifyWithNew(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.ModifyWithNewRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().ModifyWithNew(),
		decoderv1.NewModifyWithNewDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerConfigMove assembles the handler of the context move write.
func WebServerConfigMove(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.MoveRequest, wirev1.WriteResponse] {
	return NewTool(eps.WebServerConfigs().Move(),
		decoderv1.NewMoveDecoder(), encoderv1.NewWriteResponseEncoder())
}

// WebServerBinCMDExec assembles the handler of the binary command tool.
func WebServerBinCMDExec(eps epv1.EndpointsFactory) mcp.ToolHandlerFor[wirev1.BinCMDExecRequest, wirev1.BinCMDExecResponse] {
	return NewTool(eps.WebServerBinCMDs().Execute(),
		decoderv1.NewBinCMDExecDecoder(), encoderv1.NewBinCMDExecEncoder())
}
