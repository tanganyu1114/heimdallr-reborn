package v1

import (
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	handlerv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/handler"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolDefinition declares one tool of the service.
//
// It carries the declaration the registry mounts and the assembler that binds
// it to the handler subpackage. The declaration is static, so the table needs
// no factory: the schema of the tool is a function of the very types the
// handler decodes into and answers with, and only the mounting waits for the
// transport.
type toolDefinition struct {
	name        string
	description string
	metadata    mcpregisterv1.MethodMetadata
	inputSchema any
	bind        func(Factory) mcpregisterv1.MethodRegistration
}

// newToolDefinition declares one tool.
//
// inputSchema stays nil for the tools whose arguments the SDK can derive from
// the Go type; it carries the hand written schema of the recursive ones.
func newToolDefinition[In, Out any](
	name, description string, metadata mcpregisterv1.MethodMetadata, inputSchema any,
	assemble func(epv1.EndpointsFactory) mcp.ToolHandlerFor[In, Out],
) toolDefinition {
	return toolDefinition{
		name:        name,
		description: description,
		metadata:    metadata,
		inputSchema: inputSchema,
		bind: func(txp Factory) mcpregisterv1.MethodRegistration {
			return toolRegistration(name, description, metadata, inputSchema, assemble(txp.Endpoints()))
		},
	}
}

// toolRegistration declares one tool. inputSchema stays nil for the tools whose
// arguments the SDK can derive from the Go type; it carries the hand written
// schema of the recursive ones.
func toolRegistration[In, Out any](
	name, description string, metadata mcpregisterv1.MethodMetadata, inputSchema any,
	handler mcp.ToolHandlerFor[In, Out],
) mcpregisterv1.MethodRegistration {
	return mcpregisterv1.NewToolRegistration(name, &mcp.Tool{
		Name:        name,
		Description: description,
		InputSchema: inputSchema,
	}, handler).WithMetadata(metadata)
}

// readTool declares one read tool.
func readTool[In, Out any](
	name, description string, assemble func(epv1.EndpointsFactory) mcp.ToolHandlerFor[In, Out],
) toolDefinition {
	return newToolDefinition(name, description, readMetadata(), nil, assemble)
}

// writeTool declares one write tool.
func writeTool[In, Out any](
	name, description string, highPrivileged bool, assemble func(epv1.EndpointsFactory) mcp.ToolHandlerFor[In, Out],
) toolDefinition {
	return newToolDefinition(name, description, writeMetadata(highPrivileged), nil, assemble)
}

// writeToolWithSchema declares one write tool whose arguments refer to
// themselves, so the SDK cannot derive the schema from the Go type.
func writeToolWithSchema[In, Out any](
	name, description string, highPrivileged bool, inputSchema any,
	assemble func(epv1.EndpointsFactory) mcp.ToolHandlerFor[In, Out],
) toolDefinition {
	return newToolDefinition(name, description, writeMetadata(highPrivileged), inputSchema, assemble)
}

// toolDefinitions declares every tool the service knows, in mounting order.
//
// The declaration carries only business decisions: the name, the definition,
// the handler and the metadata the filters of the options package prune by.
// Duplicate detection, filtering and the mounting order are owned by the
// framework, and the SDK derives the advertised capabilities from the mounted
// method set.
func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		// Read tools.
		readTool(ToolAgentInfoGet,
			"Read the agent inventory: every group with its hosts and the facts each agent reported.",
			handlerv1.AgentInfoGet),
		readTool(ToolGroupGet,
			"Read one group of the inventory by identifier.",
			handlerv1.GroupGet),
		readTool(ToolGroupList,
			"Read one page of the groups of the inventory.",
			handlerv1.GroupList),
		readTool(ToolHostGet,
			"Read one host of the inventory by identifier. The agent token of the host is never part of the answer.",
			handlerv1.HostGet),
		readTool(ToolHostList,
			"Read one page of the hosts of the inventory.",
			handlerv1.HostList),
		readTool(ToolWebServerConfigGetOptions,
			"Read the group, host and web server tree. Every targeted tool points at a web server with the group id, host id and server name read here.",
			handlerv1.WebServerConfigGetOptions),
		readTool(ToolWebServerConfigGetTextLines,
			"Read the whole configuration of one web server as nginx text lines.",
			handlerv1.WebServerConfigGetTextLines),
		readTool(ToolWebServerConfigGetContextTextLines,
			"Read one context of one configuration file as nginx text lines.",
			handlerv1.WebServerConfigGetContextTextLines),
		readTool(ToolWebServerConfigGet,
			"Read the parsed configuration tree of one web server together with the fingerprints the write tools require.",
			handlerv1.WebServerConfigGet),
		readTool(ToolWebServerConfigGetIncluded,
			"Read the configuration files the include directives of one context pull in.",
			handlerv1.WebServerConfigGetIncluded),
		readTool(ToolWebServerConfigSearchContextPositions,
			"Locate the contexts whose text matches the keywords, so a position can be named without reading the whole file.",
			handlerv1.WebServerConfigSearchContextPositions),
		readTool(ToolWebServerStatisticsGetProxyService,
			"Read every proxied service of one web server with the position of its proxy_pass.",
			handlerv1.WebServerStatisticsGetProxyServiceInfo),
		readTool(ToolWebServerStatisticsConnectivityCheck,
			"Probe one proxied service and report the connectivity state of its proxy addresses. The _meta of the answer says whether the probe was cached, whether it is stale and when it was actually run.",
			handlerv1.WebServerStatisticsConnectivityCheck),
		readTool(ToolWebServerStatisticsExportProxyService,
			"Render the proxied services of one web server as an Excel workbook, encoded in standard base64.",
			handlerv1.WebServerStatisticsExportProxyServiceInfo),

		// Configuration write tools.
		writeTool(ToolWebServerConfigInsertWithClone,
			"Insert a copy of an existing context at a new position. Requires confirm=true.",
			false, handlerv1.WebServerConfigInsertWithClone),
		writeToolWithSchema(ToolWebServerConfigInsertWithNew,
			"Insert a newly described context at a position. Requires confirm=true.",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigInsertWithNew),
		writeTool(ToolWebServerConfigRemove,
			"Delete one context. Requires confirm=true.",
			false, handlerv1.WebServerConfigRemove),
		writeTool(ToolWebServerConfigUpdateConfig,
			"Replace the whole configuration of one web server with nginx text. Requires confirm=true.",
			false, handlerv1.WebServerConfigUpdateConfig),
		writeToolWithSchema(ToolWebServerConfigModifyContextValue,
			"Rewrite the value of one context. Requires confirm=true.",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigModifyContextValue),
		writeTool(ToolWebServerConfigModifyWithClone,
			"Overwrite one context with a copy of another. Requires confirm=true.",
			false, handlerv1.WebServerConfigModifyWithClone),
		writeTool(ToolWebServerConfigChangeEnabledState,
			"Enable or disable one context. Requires confirm=true.",
			false, handlerv1.WebServerConfigChangeEnabledState),
		writeToolWithSchema(ToolWebServerConfigModifyWithNew,
			"Overwrite one context with a newly described one. Requires confirm=true.",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigModifyWithNew),
		writeTool(ToolWebServerConfigMove,
			"Move one context to another position. Requires confirm=true.",
			false, handlerv1.WebServerConfigMove),
		writeTool(ToolWebServerBinCMDExec,
			"Run a binary command on one web server and report its output. The most privileged tool of the service: requires confirm=true and the high privileged switch.",
			true, handlerv1.WebServerBinCMDExec),
	}
}
