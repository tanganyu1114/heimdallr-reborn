// Package options defines the configuration surface of the Heimdallr MCP
// service.
//
// Every section of the YAML file maps onto exactly one struct through its
// mapstructure tags. The defaults are set by the constructors, so a section
// that the file leaves out keeps its documented default instead of a zero
// value. The generic sections (server, mcp, insecure) are the framework-owned
// option groups and are forwarded to the server configuration; the business
// sections (client, methods, connectivity, auth, log) describe what the
// service publishes and how it behaves, install the business pipeline as part
// of ApplyTo, and hand their resolved values to the assembly in the root
// package.
package options

import (
	"encoding/json"
	"time"

	"github.com/ClessLi/component-base/pkg/errors"
	cblogger "github.com/ClessLi/component-base/pkg/generic_server/logger"
	cbgenericoptions "github.com/ClessLi/component-base/pkg/generic_server/options"
	genericserver "github.com/ClessLi/component-base/pkg/generic_server/server"
	cliflag "github.com/marmotedu/component-base/pkg/cli/flag"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	svcv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/service/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1"
	txpv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1"
	"go.uber.org/zap/zapcore"

	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"
)

// Options aggregates the option sections of the Heimdallr MCP service.
//
// The four type parameters of the generic fields are the aggregates of the
// five layer pipeline. They exist only because the generic server options are
// declared over the same parameters; the business sections are plain structs
// and carry no type parameter.
type Options struct {
	GenericServerRunOptions *cbgenericoptions.MCPServerRunOptions[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory] `json:"server"   mapstructure:"server"`
	MCPServing              *cbgenericoptions.MCPServingOptions[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]   `json:"mcp"      mapstructure:"mcp"`
	InsecureServing         *cbgenericoptions.InsecureServingOptions[svcv1.Factory, storev1.Factory]                                    `json:"insecure" mapstructure:"insecure"`

	ClientOptions       *ClientOptions       `json:"client" mapstructure:"client"`
	Methods             *MethodsOptions      `json:"methods"      mapstructure:"methods"`
	ConnectivityOptions *ConnectivityOptions `json:"connectivity" mapstructure:"connectivity"`
	Auth                *AuthOptions         `json:"auth"          mapstructure:"auth"`
	Log                 *LogOptions          `json:"log"          mapstructure:"log"`
}

// Flags returns the flag sets of the command line, one set per generic
// section, laid out like the option struct.
//
// Only the generic sections are flag enabled: a single run can adjust them
// without editing the file, and the frame lets a changed flag win over the
// file while an untouched flag never overrides it. The business sections stay
// file only, they describe the published surface of the service rather than
// one run of it.
func (o *Options) Flags() (fss cliflag.NamedFlagSets) {
	o.GenericServerRunOptions.AddFlags(fss.FlagSet("server"))
	o.MCPServing.AddFlags(fss.FlagSet("mcp"))
	o.InsecureServing.AddFlags(fss.FlagSet("insecure"))

	return fss
}

// NewOptions builds the option set with every default applied.
func NewOptions() *Options {
	runOptions := cbgenericoptions.NewMCPServerRunOptions[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()
	// The logging middleware of the middleware layer is part of the shipped
	// surface, so it is enabled out of the box.
	runOptions.Middlewares = []string{mcpapiv1.MiddlewareLogging}
	// The connectivity check probes the proxied services from the API server,
	// which is the slowest call of the whole surface: the write timeout must
	// stay above client.timeout, otherwise the answer is cut before the
	// caller gives up.
	runOptions.HTTPReadTimeout = 30 * time.Second
	runOptions.HTTPWriteTimeout = 90 * time.Second
	runOptions.HTTPIdleTimeout = 120 * time.Second
	runOptions.HTTPReadHeaderTimeout = 10 * time.Second

	servingOptions := cbgenericoptions.NewMCPServingOptions[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]()
	servingOptions.SessionIdleTimeoutMinutes = 5
	servingOptions.ServerName = "heimdallr-mcp"
	servingOptions.ServerVersion = "0.1.0"
	servingOptions.Instructions = "Heimdallr nginx configuration and connectivity toolset.\n\n中文：海姆达尔的 nginx 配置与连通性工具集。"

	insecureOptions := cbgenericoptions.NewInsecureServingOptions[svcv1.Factory, storev1.Factory]()
	insecureOptions.BindPort = 8890

	return &Options{
		GenericServerRunOptions: runOptions,
		MCPServing:              servingOptions,
		InsecureServing:         insecureOptions,
		ClientOptions:           NewClientOptions(),
		Methods:                 NewMethodsOptions(),
		ConnectivityOptions:     NewConnectivityOptions(),
		Auth:                    NewAuthOptions(),
		Log:                     NewLogOptions(),
	}
}

// Complete fills in the defaults of every section and aggregates the errors.
func (o *Options) Complete() error {
	errs := make([]error, 0, 5)
	errs = append(errs, o.GenericServerRunOptions.Complete())
	errs = append(errs, o.MCPServing.Complete())
	errs = append(errs, o.InsecureServing.Complete())
	// The business sections complete without an error to report: their
	// defaults are plain values, and the client and connectivity sections
	// hand the resolved values to the assembly through their completed
	// forms.
	o.ClientOptions.Complete()
	o.ConnectivityOptions.Complete()
	o.Auth.Complete()
	errs = append(errs, o.Methods.Complete())
	errs = append(errs, o.Log.Complete())

	return code.NewAggregate(errs)
}

// ApplyTo writes the options into the server configuration.
//
// The generic sections fill the framework owned fields and the business
// sections hand their resolved values to the layers below the framework: the
// filters prune the method declarations and the transport installs its own
// control flow (the credential of the caller and the readability of the
// answers, see transport/v1.Install). The framework owns where each value is
// mounted and options names none of them. ApplyTo must run before the
// completed configuration is handed to NewMCPServer, which reads these fields
// once at construction.
func (o *Options) ApplyTo(c *genericserver.MCPServerConfig[txpv1.Factory, epv1.EndpointsFactory, svcv1.Factory, storev1.Factory]) error {
	errs := make([]error, 0, 3)
	errs = append(errs, o.GenericServerRunOptions.ApplyTo(c))
	errs = append(errs, o.MCPServing.ApplyTo(c))
	errs = append(errs, cbgenericoptions.ApplyInsecureServingToMCPConfig(o.InsecureServing, c))

	c.MethodFilters = o.Methods.NewFilters()
	txpv1.Install(c, o.MCPServing.ServerName)

	return code.NewAggregate(errs)
}

// Strings renders the options as JSON. It is meant for the startup log line
// and therefore never carries caller credentials.
func (o *Options) Strings() string {
	data, err := json.Marshal(o)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// LogOptions configures the process logger.
//
// It is the flat view of the two zap configurations of the framework logger:
// one level, one format and one set of output paths applied to both the info
// and the error stream.
type LogOptions struct {
	// Level is the minimum level of the info stream (debug, info, warn, error).
	Level string `json:"level" mapstructure:"level"`

	// Format is the encoding of both streams: console or json.
	Format string `json:"format" mapstructure:"format"`

	// Name is the logger name attached to every entry.
	Name string `json:"name" mapstructure:"name"`

	// OutputPaths lists the sinks of both streams, e.g. [stdout] or a file path.
	OutputPaths []string `json:"output-paths" mapstructure:"output-paths"`

	// DisableStacktrace disables the stack trace attached to entries at or
	// above the panic level.
	DisableStacktrace bool `json:"disable-stacktrace" mapstructure:"disable-stacktrace"`
}

// NewLogOptions returns LogOptions with the documented defaults.
func NewLogOptions() *LogOptions {
	return &LogOptions{
		Level:             "info",
		Format:            "console",
		Name:              "heimdallr-mcp",
		OutputPaths:       []string{"stdout"},
		DisableStacktrace: true,
	}
}

// Validate reports the invalid log options.
func (o *LogOptions) Validate() []error {
	errs := make([]error, 0, 3)

	var level zapcore.Level
	if err := level.UnmarshalText([]byte(o.Level)); err != nil {
		errs = append(errs, errors.Wrapf(err, "--log.level %q", o.Level))
	}

	switch o.Format {
	case "console", "json":
	default:
		errs = append(errs, errors.Errorf("--log.format %q: must be console or json", o.Format))
	}

	if len(o.OutputPaths) == 0 {
		errs = append(errs, errors.New("--log.output-paths: must not be empty"))
	}

	return errs
}

// Complete fills in the defaults that depend on the other options.
func (o *LogOptions) Complete() error {
	if o.Name == "" {
		o.Name = "heimdallr-mcp"
	}
	if len(o.OutputPaths) == 0 {
		o.OutputPaths = []string{"stdout"}
	}
	return nil
}

// ApplyTo writes the options into the framework logger configuration. The
// info stream goes to the configured sinks with errors mirrored to stderr;
// the error stream keeps the configured sinks only.
func (o *LogOptions) ApplyTo(c *cblogger.Config) error {
	c.InfoLogOpts.Format = o.Format
	c.InfoLogOpts.Name = o.Name
	c.InfoLogOpts.Level = o.Level
	c.InfoLogOpts.OutputPaths = o.OutputPaths
	c.InfoLogOpts.ErrorOutputPaths = []string{"stderr"}
	c.InfoLogOpts.DisableStacktrace = o.DisableStacktrace

	c.ErrLogOpts.Format = o.Format
	c.ErrLogOpts.Name = o.Name
	c.ErrLogOpts.Level = "error"
	c.ErrLogOpts.OutputPaths = o.OutputPaths
	c.ErrLogOpts.ErrorOutputPaths = nil
	c.ErrLogOpts.DisableStacktrace = o.DisableStacktrace

	return nil
}
