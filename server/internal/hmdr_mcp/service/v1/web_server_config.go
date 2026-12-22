package v1

import (
	"context"
	"encoding/json"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
)

// webServerConfigService serves the nginx configuration of the web servers.
type webServerConfigService struct {
	factory *serviceFactory
}

// GetOptions reads the group, host and web server tree.
func (s *webServerConfigService) GetOptions(
	ctx context.Context, _ mcpapiv1.GetOptionsReq,
) (mcpapiv1.GetOptionsResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.GetOptionsResp{}, err
	}
	options, err := s.factory.store.WebServerConfigs().GetOptions(ctx)
	if err != nil {
		return mcpapiv1.GetOptionsResp{}, err
	}
	return mcpapiv1.GetOptionsResp{Options: NewGroupMetasView(options)}, nil
}

// GetConfigTextLines reads the whole configuration as text lines.
func (s *webServerConfigService) GetConfigTextLines(
	ctx context.Context, req mcpapiv1.GetConfigTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	if err := s.prepareRead(ctx, req.Options); err != nil {
		return mcpapiv1.TextLinesResp{}, err
	}
	lines, err := s.factory.store.WebServerConfigs().GetConfigTextLines(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.TextLinesResp{}, err
	}
	return mcpapiv1.TextLinesResp{Lines: lines}, nil
}

// GetContextTextLines reads one context of the configuration as text lines.
func (s *webServerConfigService) GetContextTextLines(
	ctx context.Context, req mcpapiv1.GetContextTextLinesReq,
) (mcpapiv1.TextLinesResp, error) {
	if err := s.prepareRead(ctx, req.Options.WebServerOptions); err != nil {
		return mcpapiv1.TextLinesResp{}, err
	}
	if err := s.prepareContextRead(ctx, req.Options.WebServerOptions, req.Options.Config,
		&req.Options.OriginalFingerprints); err != nil {
		return mcpapiv1.TextLinesResp{}, err
	}
	lines, err := s.factory.store.WebServerConfigs().GetContextTextLines(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.TextLinesResp{}, err
	}
	return mcpapiv1.TextLinesResp{Lines: lines}, nil
}

// GetConfig reads the parsed configuration of one web server.
//
// The answer carries the fingerprints of the files it was parsed from: the
// write tools refuse to act on a configuration that changed since then.
func (s *webServerConfigService) GetConfig(
	ctx context.Context, req mcpapiv1.GetConfigReq,
) (mcpapiv1.GetConfigResp, error) {
	if err := s.prepareRead(ctx, req.Options); err != nil {
		return mcpapiv1.GetConfigResp{}, err
	}
	ngconf, fingerprints, err := s.factory.store.WebServerConfigs().GetConfig(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.GetConfigResp{}, err
	}
	if ngconf == nil {
		return mcpapiv1.GetConfigResp{}, code.WithCode(code.ErrBackendError,
			"the Heimdallr backend answered an empty configuration for %s", req.Options.ServerName)
	}
	return mcpapiv1.GetConfigResp{
		Config:       json.RawMessage(ngconf.Json()),
		Fingerprints: fingerprints,
	}, nil
}

// GetIncludedConfigs reads the include paths reachable from one context.
func (s *webServerConfigService) GetIncludedConfigs(
	ctx context.Context, req mcpapiv1.GetIncludedConfigsReq,
) (mcpapiv1.IncludedConfigsResp, error) {
	if err := s.prepareRead(ctx, req.Options.WebServerOptions); err != nil {
		return mcpapiv1.IncludedConfigsResp{}, err
	}
	if err := s.prepareContextRead(ctx, req.Options.WebServerOptions, req.Options.Config,
		&req.Options.OriginalFingerprints); err != nil {
		return mcpapiv1.IncludedConfigsResp{}, err
	}
	paths, err := s.factory.store.WebServerConfigs().GetIncludedConfigs(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.IncludedConfigsResp{}, err
	}
	return mcpapiv1.IncludedConfigsResp{Paths: paths}, nil
}

// SearchContextPositions locates the contexts matching the keywords.
func (s *webServerConfigService) SearchContextPositions(
	ctx context.Context, req mcpapiv1.SearchContextPositionsReq,
) (mcpapiv1.SearchContextPositionsResp, error) {
	if err := s.prepareRead(ctx, req.Options.WebServerOptions); err != nil {
		return mcpapiv1.SearchContextPositionsResp{}, err
	}
	if req.Options.Keywords == "" {
		return mcpapiv1.SearchContextPositionsResp{}, invalidArgument("the search keywords must not be empty")
	}
	if len(req.Options.StartingPositionList) == 0 {
		return mcpapiv1.SearchContextPositionsResp{}, invalidArgument(
			"the starting position list must not be empty, read the configuration tree first")
	}
	if err := s.ensureFingerprints(ctx, req.Options.WebServerOptions,
		&req.Options.OriginalFingerprints); err != nil {
		return mcpapiv1.SearchContextPositionsResp{}, err
	}
	positions, err := s.factory.store.WebServerConfigs().SearchContextPositions(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.SearchContextPositionsResp{}, err
	}
	return mcpapiv1.SearchContextPositionsResp{Positions: NewContextPositionsView(positions)}, nil
}

// InsertWithClone copies an existing context to a new position.
func (s *webServerConfigService) InsertWithClone(
	ctx context.Context, req mcpapiv1.InsertWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().InsertWithClone(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "insert-with-clone", err)
}

// InsertWithNew inserts a newly described context.
func (s *webServerConfigService) InsertWithNew(
	ctx context.Context, req mcpapiv1.InsertWithNewReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().InsertWithNew(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "insert-with-new", err)
}

// Remove deletes one context.
func (s *webServerConfigService) Remove(
	ctx context.Context, req mcpapiv1.RemoveReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().Remove(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "remove", err)
}

// UpdateConfig replaces the whole configuration of one web server.
func (s *webServerConfigService) UpdateConfig(
	ctx context.Context, req mcpapiv1.UpdateConfigReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if len(req.Options.Data) == 0 {
		return mcpapiv1.WriteResp{}, invalidArgument(
			"the configuration data must not be empty, read the configuration first")
	}
	if len(req.Options.OriginalFingerprints) == 0 {
		return mcpapiv1.WriteResp{}, invalidArgument(
			"the original fingerprints must not be empty, read the configuration first")
	}
	err := s.factory.store.WebServerConfigs().UpdateConfig(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "update-config", err)
}

// ModifyContextValue rewrites the value of one context.
func (s *webServerConfigService) ModifyContextValue(
	ctx context.Context, req mcpapiv1.ModifyContextValueReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Position.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().ModifyContextValue(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "modify-context-value", err)
}

// ModifyWithClone overwrites one context with a copy of another.
func (s *webServerConfigService) ModifyWithClone(
	ctx context.Context, req mcpapiv1.ModifyWithCloneReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Position.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().ModifyWithClone(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "modify-with-clone", err)
}

// ChangeContextEnabledState enables or disables one context.
func (s *webServerConfigService) ChangeContextEnabledState(
	ctx context.Context, req mcpapiv1.ChangeContextEnabledStateReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Position.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().ChangeContextEnabledState(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "change-enabled-state", err)
}

// ModifyWithNew overwrites one context with a newly described one.
func (s *webServerConfigService) ModifyWithNew(
	ctx context.Context, req mcpapiv1.ModifyWithNewReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Position.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().ModifyWithNew(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "modify-with-new", err)
}

// Move relocates one context.
func (s *webServerConfigService) Move(
	ctx context.Context, req mcpapiv1.MoveReq,
) (mcpapiv1.WriteResp, error) {
	if err := s.prepareWrite(ctx, req.Options.WebServerOptions, req.Confirm); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	if err := requireConfigName(req.Options.Position.Config); err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	err := s.factory.store.WebServerConfigs().Move(ctx, &req.Options)
	return writeResult(req.Options.ServerName, "move", err)
}

// prepareRead applies the gates every read goes through.
func (s *webServerConfigService) prepareRead(ctx context.Context, options apiv1.WebServerOptions) error {
	if err := requireToken(ctx); err != nil {
		return err
	}
	return requireWebServerTarget(options.GroupID, options.HostID, options.ServerName)
}

// prepareContextRead applies the gates of a read that points at one context.
func (s *webServerConfigService) prepareContextRead(
	ctx context.Context, options apiv1.WebServerOptions, config string,
	fingerprints *utilsV3.ConfigFingerprints,
) error {
	if err := requireConfigName(config); err != nil {
		return err
	}
	return s.ensureFingerprints(ctx, options, fingerprints)
}

// ensureFingerprints fills the fingerprints of a read when the caller sent
// none.
//
// The context tools of the backend require the fingerprints of the files they
// work on. A write has to send the ones the caller read, that is how the
// backend refuses to overwrite a change the caller never saw; a read only needs
// a consistent snapshot, so it reads the current fingerprints right before the
// call instead of making the model fetch them first.
func (s *webServerConfigService) ensureFingerprints(
	ctx context.Context, options apiv1.WebServerOptions, fingerprints *utilsV3.ConfigFingerprints,
) error {
	if len(*fingerprints) > 0 {
		return nil
	}
	_, current, err := s.factory.store.WebServerConfigs().GetConfig(ctx, &options)
	if err != nil {
		return err
	}
	*fingerprints = current
	return nil
}

// prepareWrite applies the gates every write goes through.
func (s *webServerConfigService) prepareWrite(
	ctx context.Context, options apiv1.WebServerOptions, confirm bool,
) error {
	if err := requireToken(ctx); err != nil {
		return err
	}
	if err := s.factory.requireConfirm(confirm); err != nil {
		return err
	}
	return requireWebServerTarget(options.GroupID, options.HostID, options.ServerName)
}

// writeResult turns the outcome of a write into the answer of the tool.
func writeResult(serverName, operation string, err error) (mcpapiv1.WriteResp, error) {
	if err != nil {
		return mcpapiv1.WriteResp{}, err
	}
	return mcpapiv1.WriteResp{ServerName: serverName, Operation: operation, Succeeded: true}, nil
}
