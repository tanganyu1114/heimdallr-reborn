package hmdrmcp

import (
	cblogger "github.com/ClessLi/component-base/pkg/generic_server/logger"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/config"
)

// createLogger creates a new logger instance based on the given configuration.
func createLogger(cfg *config.Config) (*cblogger.Logger, error) {
	c := cblogger.NewConfig()

	err := cfg.Log.ApplyTo(c)
	if err != nil {
		return nil, err
	}

	return c.Complete().NewLogger()
}
