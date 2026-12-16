package hmdrmcp

import (
	logV1 "github.com/ClessLi/component-base/pkg/log/v1"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/config"
)

// Run starts the service of the running configuration and blocks until the
// framework shuts it down.
//
// The framework owns the process signals: PrepareRun installs the handler and
// Run returns once the graceful shutdown of the listening servers and the MCP
// sessions has finished.
func Run(cfg *config.Config) error {
	l, err := createLogger(cfg)
	if err != nil {
		return err
	}
	err = l.Init()
	if err != nil {
		return err
	}
	defer l.Flush()

	server, err := createHeimdallrMCPServer(cfg)
	if err != nil {
		return err
	}

	logV1.Infof("Starting the Heimdallr MCP service on %s:%d, downstream %s",
		cfg.InsecureServing.BindAddress, cfg.InsecureServing.BindPort, cfg.ClientOptions.BaseURL)
	return server.PrepareRun().Run()
}
