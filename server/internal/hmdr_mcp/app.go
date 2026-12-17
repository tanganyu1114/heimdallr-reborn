package hmdrmcp

import (
	"github.com/ClessLi/component-base/pkg/app"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/config"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/options"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

const (
	// applicationName is the display name of the application frame.
	applicationName = "Heimdallr MCP"

	// commandDesc is the long description printed by --help.
	commandDesc = `Heimdallr MCP publishes the nginx configuration and connectivity surface
of Heimdallr as MCP tools, resources and a prompt over Streamable HTTP.

The process holds no database and no service account: every answer is read from
the Heimdallr API server with the credential of the MCP caller. When the
elicitation sign-in is enabled, the token obtained through the authorization
page is kept only in memory, associated with the MCP session that signed in;
account passwords are never stored, logged or written to disk.

The YAML file carries the values; the generic flags only adjust one run of it.`
)

// NewApp creates the command line application of the process.
//
// The frame is the component-base application: the options carry the flag
// sets, the frame registers -c/--config, loads the configuration file into
// the options (defaulting to mcp.yaml of the working directory), overlays the
// changed flags on it, completes and validates the options, and run turns
// them into the running configuration that starts the service.
func NewApp(basename string) *app.App {
	opts := options.NewOptions()

	return app.NewApp(
		applicationName,
		basename,
		app.WithOptions(opts),
		app.WithDescription(commandDesc),
		app.WithDefaultValidArgs(),
		app.WithRunFunc(run(opts)),
	)
}

// run returns the application run function that validates the options,
// creates the running configuration, and starts the MCP server.
func run(opts *options.Options) app.RunFunc {
	return func(_ string) error {
		if errs := opts.Validate(); len(errs) > 0 {
			return code.NewAggregate(errs)
		}

		cfg, err := config.CreateConfigFromOptions(opts)
		if err != nil {
			return err
		}

		return Run(cfg)
	}
}
