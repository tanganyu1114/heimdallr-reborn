package v1

import (
	"context"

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
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetOptions, func() []interface{} {
		return nil
	}, l.service.GetOptions, req, l.opts)
}

// GetConfigTextLines logs the configuration text read.
func (l *loggingWebServerConfigService) GetConfigTextLines(
	ctx context.Context, req mcpapiv1.GetConfigTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetTextLines, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName}
	}, l.service.GetConfigTextLines, req, l.opts)
}

// GetContextTextLines logs the context text read.
func (l *loggingWebServerConfigService) GetContextTextLines(
	ctx context.Context, req mcpapiv1.GetContextTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetContextTextLines, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Config}
	}, l.service.GetContextTextLines, req, l.opts)
}

// GetConfig logs the parsed configuration read.
func (l *loggingWebServerConfigService) GetConfig(
	ctx context.Context, req mcpapiv1.GetConfigReq,
) (mcpapiv1.GetConfigResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGet, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName}
	}, l.service.GetConfig, req, l.opts)
}

// GetIncludedConfigs logs the include lookup.
func (l *loggingWebServerConfigService) GetIncludedConfigs(
	ctx context.Context, req mcpapiv1.GetIncludedConfigsReq,
) (mcpapiv1.IncludedConfigsResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigGetIncluded, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Config}
	}, l.service.GetIncludedConfigs, req, l.opts)
}

// SearchContextPositions logs the position search.
func (l *loggingWebServerConfigService) SearchContextPositions(
	ctx context.Context, req mcpapiv1.SearchContextPositionsReq,
) (mcpapiv1.SearchContextPositionsResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigSearchContextPositions, func() []interface{} {
		return []interface{}{
			"server", req.Options.ServerName,
			"keywords", req.Options.Keywords,
			"regexp", req.Options.IsRegexpRule,
		}
	}, l.service.SearchContextPositions, req, l.opts)
}

// InsertWithClone logs the clone insert.
func (l *loggingWebServerConfigService) InsertWithClone(
	ctx context.Context, req mcpapiv1.InsertWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigInsertWithClone, func() []interface{} {
		return []interface{}{
			"server", req.Options.ServerName,
			"position", req.Options.Position.Config,
		}
	}, l.service.InsertWithClone, req, l.opts)
}

// InsertWithNew logs the new insert.
func (l *loggingWebServerConfigService) InsertWithNew(
	ctx context.Context, req mcpapiv1.InsertWithNewReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigInsertWithNew, func() []interface{} {
		return []interface{}{
			"server", req.Options.ServerName,
			"position", req.Options.Position.Config,
			"type", req.Options.TargetContext.ContextType,
		}
	}, l.service.InsertWithNew, req, l.opts)
}

// Remove logs the context removal.
func (l *loggingWebServerConfigService) Remove(
	ctx context.Context, req mcpapiv1.RemoveReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigRemove, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Config}
	}, l.service.Remove, req, l.opts)
}

// UpdateConfig logs the whole configuration write.
func (l *loggingWebServerConfigService) UpdateConfig(
	ctx context.Context, req mcpapiv1.UpdateConfigReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigUpdateConfig, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "bytes", len(req.Options.Data)}
	}, l.service.UpdateConfig, req, l.opts)
}

// ModifyContextValue logs the context value write.
func (l *loggingWebServerConfigService) ModifyContextValue(
	ctx context.Context, req mcpapiv1.ModifyContextValueReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyContextValue, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Position.Config}
	}, l.service.ModifyContextValue, req, l.opts)
}

// ModifyWithClone logs the clone overwrite.
func (l *loggingWebServerConfigService) ModifyWithClone(
	ctx context.Context, req mcpapiv1.ModifyWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyWithClone, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Position.Config}
	}, l.service.ModifyWithClone, req, l.opts)
}

// ChangeContextEnabledState logs the enable state write.
func (l *loggingWebServerConfigService) ChangeContextEnabledState(
	ctx context.Context, req mcpapiv1.ChangeContextEnabledStateReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigChangeEnabledState, func() []interface{} {
		return []interface{}{
			"server", req.Options.ServerName,
			"config", req.Options.Position.Config,
			"enabled", req.Options.TargetContext.Enabled,
		}
	}, l.service.ChangeContextEnabledState, req, l.opts)
}

// ModifyWithNew logs the new overwrite.
func (l *loggingWebServerConfigService) ModifyWithNew(
	ctx context.Context, req mcpapiv1.ModifyWithNewReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigModifyWithNew, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Position.Config}
	}, l.service.ModifyWithNew, req, l.opts)
}

// Move logs the context relocation.
func (l *loggingWebServerConfigService) Move(
	ctx context.Context, req mcpapiv1.MoveReq,
) (mcpapiv1.WriteResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerConfigMove, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "config", req.Options.Position.Config}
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
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsGetProxyService, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName}
	}, l.service.GetProxyServiceInfo, req, l.opts)
}

// ConnectivityCheckOfProxyService logs the connectivity check.
func (l *loggingWebServerStatisticsService) ConnectivityCheckOfProxyService(
	ctx context.Context, req mcpapiv1.ConnectivityCheckReq,
) (mcpapiv1.ConnectivityCheckResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsConnectivityCheck, func() []interface{} {
		return []interface{}{
			"server", req.Options.ServerName,
			"config", req.Options.Config,
			"position", req.Options.ContextPosPath,
		}
	}, l.service.ConnectivityCheckOfProxyService, req, l.opts)
}

// ExportProxyServiceInfoToExcel logs the workbook export.
func (l *loggingWebServerStatisticsService) ExportProxyServiceInfoToExcel(
	ctx context.Context, req mcpapiv1.ExportProxyServiceInfoReq,
) (mcpapiv1.ExportProxyServiceInfoResp, error) {
	return logged(ctx, mcpapiv1.ToolWebServerStatisticsExportProxyService, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName}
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
	return logged(ctx, mcpapiv1.ToolWebServerBinCMDExec, func() []interface{} {
		return []interface{}{"server", req.Options.ServerName, "args", req.Options.Args}
	}, l.service.Exec, req, l.opts)
}
