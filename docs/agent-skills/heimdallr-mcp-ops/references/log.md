# 实时日志查看（log）

## 功能说明

对应前端 `hmdr_log` 页面（`web/src/view/hmdrView/hmdr_log/index.vue`）：选择目标 Web 服务器与日志名（`access.log` / `error.log`），可带过滤正则，实时流式查看日志文本并支持启停。

**结论先行**：当前 hmdr_mcp 服务**未暴露**日志查看工具，没有可调用的 MCP 日志能力。本文件给出 MCP 现状、降级方案与非 MCP 的 WebSocket 直连协议，供 agent 在用户需要看日志时如实说明并选择可行路径。

## 页面操作与 MCP 编排映射

| 前端能力 | MCP 工具 | 现状与编排结论 |
|---|---|---|
| 目标选择（分组→主机→Web 服务器） | `web_server_config_get_options` / 资源 `heimdallr://web-servers` | 可用，仅用于辅助定位目标，不提供日志 |
| 选择日志名（`access.log` / `error.log`） | 无 | 未暴露 |
| 输入过滤正则并开始监听 | 无（`web_server_log_watcher` 为 disabled 声明） | 未暴露，不得调用或伪造结果 |
| 实时日志流展示 / 停止监听 | 无 | 降级为前端页面，或用户同意后走非 MCP WebSocket |
| 配置/统计辅助排查 | `web_server_config_get`、`web_server_config_search_context_positions`、`web_server_statistics_get_proxy_service_info`、`web_server_statistics_connectivity_check` | 可用；只能间接辅助定位问题，无法替代日志内容 |

## 关键概念

- **postponed disabled 声明**：`server/internal/hmdr_mcp/transport/v1/register.go` 的 `postponedRegistrations()` 列出了 7 个暂缓挂载的方法，其中包括 `web_server_log_watcher`（`KindTool`、`Disabled: true`、`Group: write`，**没有 Register 与 handler**）。被禁用的方法不会出现在 `tools/list`，也不能被 `tools/call` 成功调用。
- **调用 disabled 工具的表现**：不是 `IsError` 工具错误帧，而是协议层的“未知工具”错误；agent 不得以 `web_server_log_watcher` 名义发起调用或猜测其入参。
- **日志通道**：仓库中实际存在的是 `hmdr_api` 的公共 WebSocket 路由 `GET /hmdrWebSocket/ws`（`hmdr_api/controller/v1/web_server_log_watcher/watch.go`），由前端页面使用。它不是 MCP 工具，是独立通道。
- **WS 首条消息**：连接建立后客户端必须立即发送一条 `WebServerLogOptions` JSON：`{"group_id": uint, "host_id": uint, "srv_name": string, "log_name": string, "filtering_regexp_rule": string}`。
  - 字段名是 **`srv_name`**（不是 MCP 用的 `server_name`）。
  - `log_name` 必填（`access.log` 或 `error.log`），空白值会被服务端拒绝并关闭连接。
  - `filtering_regexp_rule` 可选，为空表示不过滤。
- **消息格式**：服务端以 WebSocket TextMessage 推送日志文本（可能一次包含多行，前端按 `\n` 拆分并丢弃空白行）。
- **停止方式**：发送文本 `stop`（服务端 `strings.EqualFold` 不区分大小写匹配），服务端随后结束循环并关闭连接；客户端读取失败时服务端也会收到内部 `"stop"` 信号并结束。
- **状态字段与心跳**：前端 20s 心跳（`ping`）的启动调用已被注释，服务端也没有心跳/超时机制；连接可能长期静默，agent 必须自行设置连接/读取超时与最大行数，并在结束或超限后及时关闭连接，避免悬挂。
- **路由安全性**：`/hmdrWebSocket/ws` 是公共路由（不校验 JWT），依赖部署网络隔离；它**不使用** MCP 的授权页登录凭据机制。是否允许连接由部署网络与用户决定。

## 可视化展示

- `配置结构` / `配置详情（Nginx 配置文本）` 双视图切换仅用于配置结构展示/配置编辑（`conf-struct`）的 nginx 配置上下文，不适用于日志；配置文件展示（`conf-view`）的整份原生配置文本全量展示也不使用该双视图。
- 日志文本使用 fenced `text` 代码块或带行号的列表展示；限制最大行数与时间上限，超限后停止接收并标注“已截断”。
- 明确标注来源为“WebSocket 降级通道”（非 MCP 工具结果）；日志真实性与内容安全约束见“注意事项”。
- 展示占位格式：

```text
# 来源：WebSocket 降级通道（非 MCP）；仅展示前 N 行，超出已截断
YYYY/MM/DD HH:MM:SS [error] ...
```

## 输入输出

当前无 MCP 工具可列出输入输出。降级路径的 WS 协议字段：

| 方向 | 内容 | 说明 |
|---|---|---|
| 客户端 → 服务端（首条消息） | `WebServerLogOptions` JSON | `{group_id, host_id, srv_name, log_name, filtering_regexp_rule}` |
| 服务端 → 客户端 | 日志文本行（TextMessage） | 匹配过滤正则的日志内容 |
| 客户端 → 服务端 | `stop` | 不区分大小写；结束监听 |
| 连接关闭 | 服务端直接关闭连接 | `log_name` 为空、首条消息非法 JSON、目标无日志源、读取错误等 |

## 编排步骤（降级流程）

1. **如实告知**：按上文“页面操作与 MCP 编排映射”与“关键概念”向用户说明当前 hmdr_mcp 未暴露日志监听工具，无法通过 `tools/call` 获取日志。
2. **提供选项**：
   - 首选：使用前端 `hmdr_log` 页面查看实时日志（页面在点击“开启”后建立 WebSocket 并发送配置）；或由管理员确认部署已启用相应能力。
   - 辅助：用 MCP 只读配置/统计工具辅助排查（例如 `web_server_config_search_context_positions` 定位 proxy_pass、`web_server_config_get_context_text_lines` 查看相关上下文、`web_server_statistics_connectivity_check` 验证连通性），并明确说明这些是间接手段、不含日志内容。
3. **WS 降级（仅当满足全部条件）**：
   - agent 具备非 MCP 的 WebSocket 客户端能力；
   - 用户明确同意使用部署的 WebSocket 通道，且已按“路由安全性”向其说明该通道的风险；
   - 已从部署配置（前端环境变量 `VUE_APP_WS`，例如 `ws://<hmdr-host>/hmdrWebSocket/ws`）获得 WS 地址，而非写死。
4. **执行 WS 监听**：连接 → 发送首条配置 JSON → 接收并累计日志行 → 达到用户要求或超限后发送 `stop` → 关闭连接。
5. **报告结果**：按“可视化展示”标注来源并汇总日志，安全约束见“注意事项”。

## 调用示例（WS 降级，占位地址）

> 地址来自部署项 `VUE_APP_WS`，以下 `<hmdr-host>` 为占位符，禁止写死具体 IP/端口。

步骤 1：建立连接。

```text
ws://<hmdr-host>/hmdrWebSocket/ws
```

步骤 2：连接打开后，发送首条配置（字段规则见“WS 首条消息”）：

```json
{
  "group_id": 1,
  "host_id": 2,
  "srv_name": "web-a",
  "log_name": "error.log",
  "filtering_regexp_rule": "upstream|connect\\(\\) failed"
}
```

步骤 3：持续接收 TextMessage，按行累积（例如收到）：

```text
YYYY/MM/DD HH:MM:SS [error] 123#0: *1 connect() failed (111: Connection refused) while connecting to upstream
```

步骤 4：满足用户需求或达到上限后，发送文本：

```text
stop
```

步骤 5：等待服务端关闭或主动关闭连接；如实汇总，注明来自 WS 降级通道。

说明：上例日志时间与编号仅为格式示意，不对应任何真实环境。

## 失败回退与降级

- **`tools/call` 收到未知工具协议错误**：立即停止尝试，按第 1–2 步降级，不重试、不换名猜测。
- **用户拒绝 WS 降级 / 无 WS 能力 / 无部署地址**：只使用前端页面与 MCP 只读配置、统计工具辅助排查，并明确告知日志内容不可获取。
- **WS 连接失败或立即关闭**：
  - 首条消息非法 JSON → 检查 JSON 语法；
  - `log_name` 为空 → 补 `access.log` 或 `error.log`；
  - 目标不存在/网络不通 → 重新确认目标三元组与部署地址，如实报告“WebSocket 通道连接失败”，不伪装成 MCP 工具错误；
  - 绝不因为连接失败而编造日志。
- **输出量过大**：按“可视化展示”的限行与截断规则主动发送 `stop` 并告知用户已截断。
- **网络隔离未放行**：如实报告连接失败，并提示管理员按“路由安全性”确认网络可达性。

## 注意事项

- **监听期间不能修改过滤规则或日志名**：要更换必须先发送 `stop` 断开，再重新连接并发送新的首条消息。
- **通道与安全**：所有结果与失败都要说明通道是 MCP 还是 WebSocket（展示来源标注见“可视化展示”），不得把 WS 结果说成 MCP 工具返回，也不得声称调用了 `web_server_log_watcher` 或虚构日志行；不输出凭据、token 或与任务无关的敏感日志内容，不写死部署地址与端口。
- **维护提示**：若未来 `web_server_log_watcher` 从未禁用状态启用（出现在 `tools/list`、有对应 handler 与 schema），应按维护约定更新本文件、`SKILL.md` 路由表与 `manifest.json` 版本，并以 `tools_contract.json` 为准。
