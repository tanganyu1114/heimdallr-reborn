package v1

// The names of the MCP methods.
//
// A name is the contract of the MCP surface: it is the tools/call name, the
// registration key, the value the operators put in methods.enabled and
// methods.disabled and the name the middleware logs. The names live here, with
// the rest of the contract, so the transport that declares them and the
// middleware that logs them cannot drift apart: a rename is a compile error in
// every layer instead of a silently wrong log line.
const (
	// The inventory reads.
	ToolAgentInfoGet = "agent_info_get"
	ToolGroupGet     = "group_get"
	ToolGroupList    = "group_list"
	ToolHostGet      = "host_get"
	ToolHostList     = "host_list"

	// The configuration reads.
	ToolWebServerConfigGetOptions             = "web_server_config_get_options"
	ToolWebServerConfigGetTextLines           = "web_server_config_get_text_lines"
	ToolWebServerConfigGetContextTextLines    = "web_server_config_get_context_text_lines"
	ToolWebServerConfigGet                    = "web_server_config_get"
	ToolWebServerConfigGetIncluded            = "web_server_config_get_included"
	ToolWebServerConfigSearchContextPositions = "web_server_config_search_context_positions"

	// The statistics reads.
	ToolWebServerStatisticsGetProxyService    = "web_server_statistics_get_proxy_service_info"
	ToolWebServerStatisticsConnectivityCheck  = "web_server_statistics_connectivity_check"
	ToolWebServerStatisticsExportProxyService = "web_server_statistics_export_proxy_service_info"

	// The configuration writes.
	ToolWebServerConfigInsertWithClone    = "web_server_config_insert_with_clone"
	ToolWebServerConfigInsertWithNew      = "web_server_config_insert_with_new"
	ToolWebServerConfigRemove             = "web_server_config_remove"
	ToolWebServerConfigUpdateConfig       = "web_server_config_update_config"
	ToolWebServerConfigModifyContextValue = "web_server_config_modify_context_value"
	ToolWebServerConfigModifyWithClone    = "web_server_config_modify_with_clone"
	ToolWebServerConfigChangeEnabledState = "web_server_config_change_enabled_state"
	ToolWebServerConfigModifyWithNew      = "web_server_config_modify_with_new"
	ToolWebServerConfigMove               = "web_server_config_move"

	// The commands.
	ToolWebServerBinCMDExec = "web_server_bin_cmd_exec"
)
