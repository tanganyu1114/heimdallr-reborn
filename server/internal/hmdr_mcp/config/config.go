// Package config provides the running configuration of the Heimdallr MCP
// service.
//
// Config carries the options of one run and nothing else: the configuration
// file is loaded into the options by the application frame, and the server
// configuration, business pipeline included, is assembled by the options and
// the root package next to the server entry point.
package config

import (
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/options"
)

// Config holds the complete configuration of one run of the service.
type Config struct {
	*options.Options
}

// CreateConfigFromOptions creates a running configuration instance based on
// the given command line or configuration file options.
func CreateConfigFromOptions(opts *options.Options) (*Config, error) {
	return &Config{opts}, nil
}
