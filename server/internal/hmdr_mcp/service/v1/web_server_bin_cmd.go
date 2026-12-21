package v1

import (
	"context"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// webServerBinCMDService runs binary commands on the web servers.
type webServerBinCMDService struct {
	factory *serviceFactory
}

// Exec runs one binary command on one web server.
//
// The command is the highest privilege the service exposes: it changes the
// state of a host beyond the configuration files, so it goes through the same
// confirmation gate as the writes.
func (s *webServerBinCMDService) Exec(
	ctx context.Context, req mcpapiv1.BinCMDExecReq,
) (mcpapiv1.BinCMDExecResp, error) {
	if err := requireToken(ctx); err != nil {
		return mcpapiv1.BinCMDExecResp{}, err
	}
	if err := s.factory.requireConfirm(req.Confirm); err != nil {
		return mcpapiv1.BinCMDExecResp{}, err
	}
	if err := requireWebServerTarget(req.Options.GroupID, req.Options.HostID, req.Options.ServerName); err != nil {
		return mcpapiv1.BinCMDExecResp{}, err
	}
	if len(req.Options.Args) == 0 {
		return mcpapiv1.BinCMDExecResp{}, invalidArgument("the command arguments must not be empty")
	}
	resp, err := s.factory.store.WebServerBinCMDs().Exec(ctx, &req.Options)
	if err != nil {
		return mcpapiv1.BinCMDExecResp{}, err
	}
	if resp == nil {
		return mcpapiv1.BinCMDExecResp{}, code.WithCode(code.ErrBackendError,
			"the Heimdallr backend answered no result for the command on %s", req.Options.ServerName)
	}
	return mcpapiv1.BinCMDExecResp{
		Successful: resp.Successful,
		Stdout:     resp.Stdout,
		Stderr:     resp.Stderr,
	}, nil
}
