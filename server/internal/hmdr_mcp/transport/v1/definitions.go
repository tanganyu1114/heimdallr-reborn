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
			"Read the agent inventory: every group with its hosts and the facts each agent reported.\n\n中文：读取 agent 清单：每个分组及其主机，以及各 agent 上报的运行信息。",
			handlerv1.AgentInfoGet),
		readTool(ToolGroupGet,
			"Read one group of the inventory by identifier.\n\n中文：按标识符读取清单中的一个分组。",
			handlerv1.GroupGet),
		readTool(ToolGroupList,
			"Read one page of the groups of the inventory.\n\n中文：读取清单中分组的一页数据。",
			handlerv1.GroupList),
		readTool(ToolHostGet,
			"Read one host of the inventory by identifier. The agent token of the host is never part of the answer.\n\n中文：按标识符读取清单中的一台主机。响应永远不会包含主机的 agent token。",
			handlerv1.HostGet),
		readTool(ToolHostList,
			"Read one page of the hosts of the inventory.\n\n中文：读取清单中主机的一页数据。",
			handlerv1.HostList),
		readTool(ToolWebServerConfigGetOptions,
			"Read the group, host and web server tree. Every targeted tool points at a web server with the group id, host id and server name read here.\n\n中文：读取分组、主机与 Web 服务器树。所有定向工具都使用此处读到的 group id、host id 和 server name 指向目标 Web 服务器。",
			handlerv1.WebServerConfigGetOptions),
		readTool(ToolWebServerConfigGetTextLines,
			"Read the whole configuration of one web server as nginx text lines.\n\n中文：以 nginx 文本行的形式读取一台 Web 服务器的完整配置。",
			handlerv1.WebServerConfigGetTextLines),
		readTool(ToolWebServerConfigGetContextTextLines,
			"Read one context of one configuration file as nginx text lines.\n\n中文：以 nginx 文本行的形式读取某个配置文件中一个上下文的文本。",
			handlerv1.WebServerConfigGetContextTextLines),
		readTool(ToolWebServerConfigGet,
			"Read the parsed configuration tree of one web server together with the fingerprints the write tools require.\n\n中文：读取一台 Web 服务器的解析后配置树，以及写工具所需的文件指纹。",
			handlerv1.WebServerConfigGet),
		readTool(ToolWebServerConfigGetIncluded,
			"Read the configuration files the include directives of one context pull in.\n\n中文：读取某个上下文的 include 指令所引入的配置文件路径。",
			handlerv1.WebServerConfigGetIncluded),
		readTool(ToolWebServerConfigSearchContextPositions,
			"Locate the contexts whose text matches the keywords, so a position can be named without reading the whole file.\n\n中文：定位文本匹配关键字的上下文，无需读取整个文件即可给出上下文位置。",
			handlerv1.WebServerConfigSearchContextPositions),
		readTool(ToolWebServerStatisticsGetProxyService,
			"Read every proxied service of one web server with the position of its proxy_pass.\n\n中文：读取一台 Web 服务器的全部反向代理服务及其 proxy_pass 所在位置。",
			handlerv1.WebServerStatisticsGetProxyServiceInfo),
		readTool(ToolWebServerStatisticsConnectivityCheck,
			"Probe one proxied service and report the connectivity state of its proxy addresses. The _meta of the answer says whether the probe was cached, whether it is stale and when it was actually run.\n\n中文：探测一个反向代理服务并报告其代理地址的连通性状态。响应的 _meta 字段说明探测结果是否来自缓存、是否已过期以及实际执行探测的时间。",
			handlerv1.WebServerStatisticsConnectivityCheck),
		readTool(ToolWebServerStatisticsExportProxyService,
			"Render the proxied services of one web server as an Excel workbook, encoded in standard base64.\n\n中文：将一台 Web 服务器的反向代理服务渲染为 Excel 工作簿，并以标准 base64 编码返回。",
			handlerv1.WebServerStatisticsExportProxyServiceInfo),

		// Configuration write tools.
		writeTool(ToolWebServerConfigInsertWithClone,
			"Insert a copy of an existing context at a new position. Requires confirm=true.\n\n中文：在指定位置插入一个已有上下文的副本。需要 confirm=true。",
			false, handlerv1.WebServerConfigInsertWithClone),
		writeToolWithSchema(ToolWebServerConfigInsertWithNew,
			"Insert a newly described context at a position. Requires confirm=true.\n\n中文：在指定位置插入一个新描述的上下文。需要 confirm=true。",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigInsertWithNew),
		writeTool(ToolWebServerConfigRemove,
			"Delete one context. Requires confirm=true.\n\n中文：删除一个上下文。需要 confirm=true。",
			false, handlerv1.WebServerConfigRemove),
		writeTool(ToolWebServerConfigUpdateConfig,
			"Replace the whole configuration of one web server with a JSON configuration tree. Requires confirm=true.\n\n中文：使用 JSON 配置树替换一台 Web 服务器的整份配置。需要 confirm=true。",
			false, handlerv1.WebServerConfigUpdateConfig),
		writeToolWithSchema(ToolWebServerConfigModifyContextValue,
			"Rewrite the value of one context. Requires confirm=true.\n\n中文：改写一个上下文的值。需要 confirm=true。",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigModifyContextValue),
		writeTool(ToolWebServerConfigModifyWithClone,
			"Overwrite one context with a copy of another. Requires confirm=true.\n\n中文：使用另一个上下文的副本覆盖指定上下文。需要 confirm=true。",
			false, handlerv1.WebServerConfigModifyWithClone),
		writeTool(ToolWebServerConfigChangeEnabledState,
			"Enable or disable one context. Requires confirm=true.\n\n中文：启用或禁用一个上下文。需要 confirm=true。",
			false, handlerv1.WebServerConfigChangeEnabledState),
		writeToolWithSchema(ToolWebServerConfigModifyWithNew,
			"Overwrite one context with a newly described one. Requires confirm=true.\n\n中文：使用新描述的上下文覆盖指定上下文。需要 confirm=true。",
			false, wirev1.NewContextToolInputSchema(), handlerv1.WebServerConfigModifyWithNew),
		writeTool(ToolWebServerConfigMove,
			"Move one context to another position. Requires confirm=true.\n\n中文：将一个上下文移动到另一个位置。需要 confirm=true。",
			false, handlerv1.WebServerConfigMove),
		writeTool(ToolWebServerBinCMDExec,
			"Run a binary command on one web server and report its output. The most privileged tool of the service: requires confirm=true and the high privileged switch.\n\n中文：在一台 Web 服务器上执行二进制命令并返回其输出。这是服务中权限最高的工具：需要 confirm=true 并开启高权限开关。",
			true, handlerv1.WebServerBinCMDExec),
	}
}
