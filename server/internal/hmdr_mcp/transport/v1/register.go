package v1

import (
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	handlerv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/handler"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcpregisterv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/method_register/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The names of the tools.
//
// They are the tools/call names, the registration keys, the names the
// operators put in methods.enabled / methods.disabled and the names the
// logging middleware writes, so they live in the contract package; the aliases
// below keep the declaration table of this package readable and make a rename
// a compile error in every layer.
const (
	ToolAgentInfoGet                          = mcpapiv1.ToolAgentInfoGet
	ToolGroupGet                              = mcpapiv1.ToolGroupGet
	ToolGroupList                             = mcpapiv1.ToolGroupList
	ToolHostGet                               = mcpapiv1.ToolHostGet
	ToolHostList                              = mcpapiv1.ToolHostList
	ToolWebServerConfigGetOptions             = mcpapiv1.ToolWebServerConfigGetOptions
	ToolWebServerConfigGetTextLines           = mcpapiv1.ToolWebServerConfigGetTextLines
	ToolWebServerConfigGetContextTextLines    = mcpapiv1.ToolWebServerConfigGetContextTextLines
	ToolWebServerConfigGet                    = mcpapiv1.ToolWebServerConfigGet
	ToolWebServerConfigGetIncluded            = mcpapiv1.ToolWebServerConfigGetIncluded
	ToolWebServerConfigSearchContextPositions = mcpapiv1.ToolWebServerConfigSearchContextPositions
	ToolWebServerStatisticsGetProxyService    = mcpapiv1.ToolWebServerStatisticsGetProxyService
	ToolWebServerStatisticsConnectivityCheck  = mcpapiv1.ToolWebServerStatisticsConnectivityCheck
	ToolWebServerStatisticsExportProxyService = mcpapiv1.ToolWebServerStatisticsExportProxyService

	ToolWebServerConfigInsertWithClone    = mcpapiv1.ToolWebServerConfigInsertWithClone
	ToolWebServerConfigInsertWithNew      = mcpapiv1.ToolWebServerConfigInsertWithNew
	ToolWebServerConfigRemove             = mcpapiv1.ToolWebServerConfigRemove
	ToolWebServerConfigUpdateConfig       = mcpapiv1.ToolWebServerConfigUpdateConfig
	ToolWebServerConfigModifyContextValue = mcpapiv1.ToolWebServerConfigModifyContextValue
	ToolWebServerConfigModifyWithClone    = mcpapiv1.ToolWebServerConfigModifyWithClone
	ToolWebServerConfigChangeEnabledState = mcpapiv1.ToolWebServerConfigChangeEnabledState
	ToolWebServerConfigModifyWithNew      = mcpapiv1.ToolWebServerConfigModifyWithNew
	ToolWebServerConfigMove               = mcpapiv1.ToolWebServerConfigMove
	ToolWebServerBinCMDExec               = mcpapiv1.ToolWebServerBinCMDExec
)

// The groups, labels and visibility classes the method declarations carry.
//
// A declaration is written against these constants, and the filters of the
// options package prune it by the very same values. They belong to the
// transport declaration surface: the transport names them, the options package
// reads them back.
const (
	// GroupRead marks a method that only reads the backend.
	GroupRead = "read"

	// GroupWrite marks a method that changes the backend.
	GroupWrite = "write"

	// LabelPrivilege is the label that grades how dangerous a method is.
	LabelPrivilege = "privilege"

	// PrivilegeHigh marks a method that acts beyond the configuration files.
	PrivilegeHigh = "high"
)

// readMetadata marks the methods that only read the backend.
func readMetadata() mcpregisterv1.MethodMetadata {
	return mcpregisterv1.MethodMetadata{
		Group:      GroupRead,
		Visibility: GroupRead,
	}
}

// writeMetadata marks the methods that change the backend.
func writeMetadata(highPrivileged bool) mcpregisterv1.MethodMetadata {
	metadata := mcpregisterv1.MethodMetadata{
		Group:      GroupWrite,
		Visibility: GroupWrite,
	}
	if highPrivileged {
		metadata.Labels = map[string]string{LabelPrivilege: PrivilegeHigh}
	}
	return metadata
}

// NewMethodRegistrations declares every method the service knows.
//
// The tools come from the declaration table of definitions.go: this function
// only mounts them on the transport it is given. The declaration carries only
// business decisions: the name, the definition and the handler, plus the
// metadata the filters of the options package prune by. Duplicate detection,
// filtering and the mounting order are owned by the framework, and the SDK
// derives the advertised capabilities from the mounted method set.
func NewMethodRegistrations(txp Factory) []mcpregisterv1.MethodRegistration {
	definitions := toolDefinitions()
	registrations := make([]mcpregisterv1.MethodRegistration, 0, len(definitions)+12)
	for _, definition := range definitions {
		registrations = append(registrations, definition.bind(txp))
	}

	// Resources.
	endpoints := txp.Endpoints()
	registrations = append(registrations,
		readResource(handlerv1.AgentsResource(endpoints), "agents", wirev1.AgentsResourceURI,
			"The agent inventory: every group with its hosts and the facts each agent reported.\n\n中文：agent 清单：每个分组及其主机，以及各 agent 上报的运行信息。"),
		readResource(handlerv1.GroupsResource(endpoints), "groups", wirev1.GroupsResourceURI,
			"The groups of the inventory, the first 100 of them.\n\n中文：清单中的分组，最多返回前 100 个。"),
		readResource(handlerv1.HostsResource(endpoints), "hosts", wirev1.HostsResourceURI,
			"The hosts of the inventory, the first 100 of them. The agent token of a host is never part of the answer.\n\n中文：清单中的主机，最多返回前 100 台。响应永远不会包含主机的 agent token。"),
		readResource(handlerv1.WebServersResource(endpoints), "web-servers", wirev1.WebServersResourceURI,
			"The group, host and web server tree the targeted tools point at.\n\n中文：定向工具所指向的分组、主机与 Web 服务器树。"),
	)

	// Prompt.
	registrations = append(registrations, mcpregisterv1.NewPromptRegistration(
		wirev1.DiagnoseProxyConnectivityPrompt,
		&mcp.Prompt{
			Name:        wirev1.DiagnoseProxyConnectivityPrompt,
			Description: "Walk through the tools that tell a broken upstream from a broken proxy_pass configuration.\n\n中文：引导依次调用相关工具，区分上游故障与 proxy_pass 配置错误。",
		},
		handlerv1.DiagnoseProxyConnectivity(),
	).WithMetadata(readMetadata()))

	return append(registrations, postponedRegistrations()...)
}

// readResource declares one read resource.
func readResource(
	handler mcp.ResourceHandler, name, uri, description string,
) mcpregisterv1.MethodRegistration {
	return mcpregisterv1.NewResourceRegistration(uri, &mcp.Resource{
		Name:        name,
		URI:         uri,
		MIMEType:    "application/json",
		Description: description,
	}, handler).WithMetadata(readMetadata())
}

// postponedRegistrations declares the capabilities a later version mounts.
//
// They carry no handler: the Disabled metadata keeps them out of the
// registration, and the declaration itself documents what the service knows
// about but does not expose yet. Expanding the SDK is the condition for
// mounting them, not a change of this table.
func postponedRegistrations() []mcpregisterv1.MethodRegistration {
	names := []string{
		"group_create",
		"group_update",
		"group_delete",
		"host_create",
		"host_update",
		"host_delete",
		"web_server_log_watcher",
	}
	postponed := make([]mcpregisterv1.MethodRegistration, 0, len(names))
	for _, name := range names {
		postponed = append(postponed, mcpregisterv1.MethodRegistration{
			Name: name,
			Kind: mcpregisterv1.KindTool,
			Metadata: mcpregisterv1.MethodMetadata{
				Disabled:   true,
				Group:      GroupWrite,
				Visibility: GroupWrite,
			},
		})
	}
	return postponed
}
