package handler

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// diagnoseConnectivityText is the guidance the diagnosis prompt hands to the
// model.
//
// The prompt is static on purpose: it costs nothing on the backend and can be
// requested by a client that holds no credential yet. The tools it names do
// the work, in the order that tells "the upstream is down" from "the
// configuration is wrong" with the fewest calls.
const diagnoseConnectivityText = `Diagnose the connectivity of a proxied service of Heimdallr.

1. Call web_server_config_get_options to learn the group id, the host id and the
   server name of the web server to inspect. Every other tool points its target
   with those three values.
2. Call web_server_statistics_get_proxy_service_info on that web server to list
   the proxied services and the context_pos_path of each one.
3. Call web_server_statistics_connectivity_check on the suspect service. Read
   the connectivity state of every proxy address it reports. The _meta of the
   answer says whether the probe was cached, whether it is stale and when it was
   actually run: a cached answer may be up to one success TTL old, so repeat the
   call only when the answer must be current.
4. When the probe fails, call web_server_config_get on the same web server and
   read the context at the reported context_pos_path. Compare the proxy_pass
   target and the proxy protocol with what the probe tried to reach.
5. Report the position of the failing proxy_pass, the address the probe tried
   and the state it observed. Do not change the configuration unless the user
   asks for a change: the write tools require confirm=true for that reason.

中文指引：
1. 调用 web_server_config_get_options 获取待检查 Web 服务器的 group id、host id 和 server name；其他工具都使用这三个值指定目标。
2. 对该 Web 服务器调用 web_server_statistics_get_proxy_service_info，列出反向代理服务及各自的 context_pos_path。
3. 对可疑服务调用 web_server_statistics_connectivity_check，读取其报告的每个代理地址的连通性状态。响应的 _meta 说明探测结果是否来自缓存、是否已过期以及实际执行探测的时间：缓存结果可能最多滞后一个成功 TTL，只有需要最新结果时才重复调用。
4. 探测失败时，对同一 Web 服务器调用 web_server_config_get，读取所报告 context_pos_path 处的上下文，将 proxy_pass 目标与代理协议同探测实际访问的地址进行比对。
5. 报告失败的 proxy_pass 位置、探测尝试访问的地址及观测到的状态。除非用户要求修改，否则不要更改配置：写工具要求 confirm=true 正是基于这一原因。`

// DiagnoseProxyConnectivity assembles the static diagnosis prompt handler.
//
// The prompt reads no endpoint, so it needs no factory: a client may request
// it before it holds a credential.
func DiagnoseProxyConnectivity() mcp.PromptHandler {
	return func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "Walk through the tools that tell a broken upstream from a broken proxy_pass configuration\n\n中文：引导依次调用相关工具，区分上游故障与 proxy_pass 配置错误。",
			Messages: []*mcp.PromptMessage{{
				Role:    mcp.Role("user"),
				Content: &mcp.TextContent{Text: diagnoseConnectivityText},
			}},
		}, nil
	}
}
