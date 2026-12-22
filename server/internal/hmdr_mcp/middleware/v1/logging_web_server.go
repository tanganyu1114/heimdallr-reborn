package v1

import (
	"context"
	"encoding/json"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"

	methodlogv1 "github.com/ClessLi/component-base/pkg/methodlog/v1"
)

// loggingWebServerConfigService logs the nginx configuration tools.
type loggingWebServerConfigService struct {
	service svcv1.WebServerConfigService
	opts    []methodlogv1.Option
}

// GetOptions logs the configuration tree read.
func (l *loggingWebServerConfigService) GetOptions(
	ctx context.Context, req mcpapiv1.GetOptionsReq,
) (mcpapiv1.GetOptionsResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetOptions, func(resp mcpapiv1.GetOptionsResp) []interface{} {
		return getOptionsRespLogInfos(resp)
	}, l.service.GetOptions, req, l.opts)
}

// GetConfigTextLines logs the configuration text read.
func (l *loggingWebServerConfigService) GetConfigTextLines(
	ctx context.Context, req mcpapiv1.GetConfigTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetTextLines, func(resp mcpapiv1.TextLinesResp) []interface{} {
		return append(webServerLogInfos(req.Options), textLinesRespLogInfos(resp)...)
	}, l.service.GetConfigTextLines, req, l.opts)
}

// GetContextTextLines logs the context text read.
func (l *loggingWebServerConfigService) GetContextTextLines(
	ctx context.Context, req mcpapiv1.GetContextTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetContextTextLines, func(resp mcpapiv1.TextLinesResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.ConfigContextPos)...)
		infos = append(infos, "req_original_fingerprints", req.Options.OriginalFingerprints)
		return append(infos, textLinesRespLogInfos(resp)...)
	}, l.service.GetContextTextLines, req, l.opts)
}

// GetConfig logs the parsed configuration read.
func (l *loggingWebServerConfigService) GetConfig(
	ctx context.Context, req mcpapiv1.GetConfigReq,
) (mcpapiv1.GetConfigResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGet, func(resp mcpapiv1.GetConfigResp) []interface{} {
		infos := webServerLogInfos(req.Options)
		return append(infos, getConfigRespLogInfos(resp)...)
	}, l.service.GetConfig, req, l.opts)
}

// GetIncludedConfigs logs the include lookup.
func (l *loggingWebServerConfigService) GetIncludedConfigs(
	ctx context.Context, req mcpapiv1.GetIncludedConfigsReq,
) (mcpapiv1.IncludedConfigsResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetIncluded, func(resp mcpapiv1.IncludedConfigsResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.ConfigContextPos)...)
		infos = append(infos, "req_original_fingerprints", req.Options.OriginalFingerprints)
		return append(infos, includedConfigsRespLogInfos(resp)...)
	}, l.service.GetIncludedConfigs, req, l.opts)
}

// SearchContextPositions logs the position search.
func (l *loggingWebServerConfigService) SearchContextPositions(
	ctx context.Context, req mcpapiv1.SearchContextPositionsReq,
) (mcpapiv1.SearchContextPositionsResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigSearchContextPositions, func(resp mcpapiv1.SearchContextPositionsResp) []interface{} {
		infos := webServerLogInfos(req.Options.WebServerOptions)
		infos = append(infos,
			"req_starting_positions", req.Options.StartingPositionList,
			"req_keywords", req.Options.Keywords,
			"req_regexp", req.Options.IsRegexpRule,
			"req_only_in_current", req.Options.IsOnlyInCurrent,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, searchContextPositionsRespLogInfos(resp)...)
	}, l.service.SearchContextPositions, req, l.opts)
}

// InsertWithClone logs the clone insert.
func (l *loggingWebServerConfigService) InsertWithClone(
	ctx context.Context, req mcpapiv1.InsertWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigInsertWithClone, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos,
			"req_target_config", req.Options.TargetContext.Config,
			"req_target_position", req.Options.TargetContext.ContextPosPath,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.InsertWithClone, req, l.opts)
}

// InsertWithNew logs the new insert.
func (l *loggingWebServerConfigService) InsertWithNew(
	ctx context.Context, req mcpapiv1.InsertWithNewReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigInsertWithNew, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos, newContextLogInfos(req.Options.TargetContext)...)
		infos = append(infos,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.InsertWithNew, req, l.opts)
}

// Remove logs the context removal.
func (l *loggingWebServerConfigService) Remove(
	ctx context.Context, req mcpapiv1.RemoveReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigRemove, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.ConfigContextPos)...)
		infos = append(infos, "req_original_fingerprints", req.Options.OriginalFingerprints)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.Remove, req, l.opts)
}

// UpdateConfig logs the whole configuration write.
func (l *loggingWebServerConfigService) UpdateConfig(
	ctx context.Context, req mcpapiv1.UpdateConfigReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigUpdateConfig, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := webServerLogInfos(req.Options.WebServerOptions)
		infos = append(infos,
			"req_bytes", len(req.Options.Data),
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.UpdateConfig, req, l.opts)
}

// ModifyContextValue logs the context value write.
func (l *loggingWebServerConfigService) ModifyContextValue(
	ctx context.Context, req mcpapiv1.ModifyContextValueReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyContextValue, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos, newContextLogInfos(req.Options.TargetContext)...)
		infos = append(infos,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.ModifyContextValue, req, l.opts)
}

// ModifyWithClone logs the clone overwrite.
func (l *loggingWebServerConfigService) ModifyWithClone(
	ctx context.Context, req mcpapiv1.ModifyWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyWithClone, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos,
			"req_target_config", req.Options.TargetContext.Config,
			"req_target_position", req.Options.TargetContext.ContextPosPath,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.ModifyWithClone, req, l.opts)
}

// ChangeContextEnabledState logs the enable state write.
func (l *loggingWebServerConfigService) ChangeContextEnabledState(
	ctx context.Context, req mcpapiv1.ChangeContextEnabledStateReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigChangeEnabledState, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos,
			"req_enabled", req.Options.TargetContext.Enabled,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.ChangeContextEnabledState, req, l.opts)
}

// ModifyWithNew logs the new overwrite.
func (l *loggingWebServerConfigService) ModifyWithNew(
	ctx context.Context, req mcpapiv1.ModifyWithNewReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyWithNew, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos, newContextLogInfos(req.Options.TargetContext)...)
		infos = append(infos,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.ModifyWithNew, req, l.opts)
}

// Move logs the context relocation.
func (l *loggingWebServerConfigService) Move(
	ctx context.Context, req mcpapiv1.MoveReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigMove, func(resp mcpapiv1.WriteResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.Position)...)
		infos = append(infos,
			"req_target_config", req.Options.TargetContext.Config,
			"req_target_position", req.Options.TargetContext.ContextPosPath,
			"req_disable_the_target", req.Options.DisableTheTarget,
			"req_original_fingerprints", req.Options.OriginalFingerprints,
		)
		return append(infos, writeRespLogInfos(resp)...)
	}, l.service.Move, req, l.opts)
}

// loggingWebServerStatisticsService logs the proxied service tools.
type loggingWebServerStatisticsService struct {
	service svcv1.WebServerStatisticsService
	opts    []methodlogv1.Option
}

// GetProxyServiceInfo logs the proxied service list read.
func (l *loggingWebServerStatisticsService) GetProxyServiceInfo(
	ctx context.Context, req mcpapiv1.GetProxyServiceInfoReq,
) (mcpapiv1.ProxyServiceInfoResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsGetProxyService, func(resp mcpapiv1.ProxyServiceInfoResp) []interface{} {
		infos := webServerLogInfos(req.Options)
		return append(infos, proxyServiceInfoRespLogInfos(resp)...)
	}, l.service.GetProxyServiceInfo, req, l.opts)
}

// ConnectivityCheckOfProxyService logs the connectivity check.
func (l *loggingWebServerStatisticsService) ConnectivityCheckOfProxyService(
	ctx context.Context, req mcpapiv1.ConnectivityCheckReq,
) (mcpapiv1.ConnectivityCheckResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsConnectivityCheck, func(resp mcpapiv1.ConnectivityCheckResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions),
			configPosLogInfos(req.Options.ConfigContextPos)...)
		return append(infos, connectivityCheckRespLogInfos(resp)...)
	}, l.service.ConnectivityCheckOfProxyService, req, l.opts)
}

// ExportProxyServiceInfoToExcel logs the workbook export.
func (l *loggingWebServerStatisticsService) ExportProxyServiceInfoToExcel(
	ctx context.Context, req mcpapiv1.ExportProxyServiceInfoReq,
) (mcpapiv1.ExportProxyServiceInfoResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsExportProxyService, func(resp mcpapiv1.ExportProxyServiceInfoResp) []interface{} {
		infos := webServerLogInfos(req.Options)
		return append(infos, exportProxyServiceInfoRespLogInfos(resp)...)
	}, l.service.ExportProxyServiceInfoToExcel, req, l.opts)
}

// loggingWebServerBinCMDService logs the binary command tool.
type loggingWebServerBinCMDService struct {
	service svcv1.WebServerBinCMDService
	opts    []methodlogv1.Option
}

// Exec logs the binary command.
func (l *loggingWebServerBinCMDService) Exec(
	ctx context.Context, req mcpapiv1.BinCMDExecReq,
) (mcpapiv1.BinCMDExecResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerBinCMDExec, func(resp mcpapiv1.BinCMDExecResp) []interface{} {
		infos := append(webServerLogInfos(req.Options.WebServerOptions), "req_args", req.Options.Args)
		return append(infos, binCMDExecRespLogInfos(resp)...)
	}, l.service.Exec, req, l.opts)
}

// webServerLogInfos returns the log fields that identify the target web server.
func webServerLogInfos(opts apiv1.WebServerOptions) []interface{} {
	return []interface{}{
		"req_group_id", opts.GroupID,
		"req_host_id", opts.HostID,
		"req_server", opts.ServerName,
	}
}

// configPosLogInfos returns the log fields of a configuration context position.
func configPosLogInfos(pos apiv1.ConfigContextPos) []interface{} {
	return []interface{}{
		"req_config", pos.Config,
		"req_position", pos.ContextPosPath,
	}
}

// newContextLogInfos returns the log fields of a newly described context.
func newContextLogInfos(meta apiv1.NewConfigContextMeta) []interface{} {
	return []interface{}{
		"req_enabled", meta.Enabled,
		"req_type", meta.ContextType,
		"req_value", meta.ContextValue,
		"req_children", meta.ChildrenContextMeta,
	}
}

// getOptionsRespLogInfos returns the log fields that summarise the option tree.
func getOptionsRespLogInfos(resp mcpapiv1.GetOptionsResp) []interface{} {
	hosts, servers := 0, 0
	for _, group := range resp.Options {
		hosts += len(group.Children)
		for _, host := range group.Children {
			servers += len(host.Children)
		}
	}
	return []interface{}{
		"resp_groups", len(resp.Options),
		"resp_hosts", hosts,
		"resp_servers", servers,
	}
}

// textLinesRespLogInfos returns the log fields of a configuration text answer.
func textLinesRespLogInfos(resp mcpapiv1.TextLinesResp) []interface{} {
	return []interface{}{"resp_bytes", len(resp.Lines)}
}

// getConfigRespLogInfos returns the log fields of a parsed configuration
// answer. The document is reduced to its size because a configuration is too
// large for one log line.
func getConfigRespLogInfos(resp mcpapiv1.GetConfigResp) []interface{} {
	return []interface{}{
		"resp_config_bytes", configDocumentBytes(resp.Config),
		"resp_original_fingerprints", resp.Fingerprints,
	}
}

// configDocumentBytes reports the size of the parsed configuration document.
func configDocumentBytes(config any) int {
	switch document := config.(type) {
	case json.RawMessage:
		return len(document)
	case []byte:
		return len(document)
	case string:
		return len(document)
	default:
		return 0
	}
}

// includedConfigsRespLogInfos returns the log fields of an include lookup
// answer.
func includedConfigsRespLogInfos(resp mcpapiv1.IncludedConfigsResp) []interface{} {
	return []interface{}{"resp_paths", resp.Paths}
}

// searchContextPositionsRespLogInfos returns the log fields of a position
// search answer. The positions are reduced to their count: a search can match
// many contexts.
func searchContextPositionsRespLogInfos(resp mcpapiv1.SearchContextPositionsResp) []interface{} {
	return []interface{}{"resp_positions", len(resp.Positions)}
}

// writeRespLogInfos returns the log fields of a configuration write answer.
func writeRespLogInfos(resp mcpapiv1.WriteResp) []interface{} {
	return []interface{}{
		"resp_operation", resp.Operation,
		"resp_succeeded", resp.Succeeded,
	}
}

// proxyServiceInfoRespLogInfos returns the log fields of a proxied service list
// answer.
func proxyServiceInfoRespLogInfos(resp mcpapiv1.ProxyServiceInfoResp) []interface{} {
	return []interface{}{"resp_items", len(resp.Items)}
}

// connectivityCheckRespLogInfos returns the log fields of a connectivity check
// answer.
func connectivityCheckRespLogInfos(resp mcpapiv1.ConnectivityCheckResp) []interface{} {
	info := resp.Info
	return []interface{}{
		"resp_location", info.Location,
		"resp_server_port", info.ServerPort,
		"resp_proxy_protocol", info.ProxyProtocol,
		"resp_proxy_address", info.ProxyAddress,
	}
}

// exportProxyServiceInfoRespLogInfos returns the log fields of a workbook
// export answer. The workbook is reduced to its size because the bytes are too
// large for one log line.
func exportProxyServiceInfoRespLogInfos(resp mcpapiv1.ExportProxyServiceInfoResp) []interface{} {
	return []interface{}{
		"resp_file_name", resp.FileName,
		"resp_workbook_bytes", len(resp.Workbook),
	}
}

// binCMDExecRespLogInfos returns the log fields of a binary command answer.
// The outputs are reduced to their sizes because a command can print a large
// amount of text.
func binCMDExecRespLogInfos(resp mcpapiv1.BinCMDExecResp) []interface{} {
	return []interface{}{
		"resp_successful", resp.Successful,
		"resp_stdout_bytes", len(resp.Stdout),
		"resp_stderr_bytes", len(resp.Stderr),
	}
}
