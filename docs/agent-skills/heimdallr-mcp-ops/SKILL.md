---
name: heimdallr-mcp-ops
description: 面向通过 MCP 客户端连接 Heimdallr（海姆达尔）hmdr_mcp 服务的外部 agent，指导其编排工具完成 nginx 配置查看与编辑、proxy_pass 反向代理服务统计与连通性检查、配置重载及日志查看降级。当用户需要查看或修改海姆达尔的 nginx 配置、定位或排查 proxy_pass、检查代理服务网络连通性、导出代理服务清单或排查代理故障时使用。
version: 0.2.0
---

# Heimdallr MCP 编排（heimdallr-mcp-ops）

本目录面向仓库外部的 agent：读者通过 MCP 客户端连接本仓库部署的 `hmdr_mcp` 服务并调用工具。本文件不依赖任何特定 IDE 或内部自动发现机制，可直接作为 Agent Skills 目录导入，或由人工/程序按 `docs/agent-skills/manifest.json` 发现。

## 适用对象与前置条件

- 读者：具备 MCP 客户端（Streamable HTTP）能力的外部 agent。
- 目标服务：Heimdallr `hmdr_mcp`（默认 `mcp.server-name: heimdallr-mcp`）。
- 默认端点：路径 `/mcp`（配置键 `mcp.mcp-path`），端口 `8890`（`insecure.bind-port`）；监听地址由 `insecure.bind-address` 配置（示例部署常为 `127.0.0.1`，仓库 `mcp.yaml.example` 示例为 `0.0.0.0`），实际地址以部署配置为准，勿在文档或回答中写死环境地址。
- 连接后先 `initialize` 并读取服务端 `instructions`；通过 `tools/list`、`resources/list`、`prompts/list` 确认当前实际启用的能力（能力可被部署配置裁剪）。

### 认证（登录与凭据）

- 登录通过 MCP 服务的授权页完成，支持两种方式：海姆达尔账号密码 + 验证码，或个人 API Key / API Secret。登录凭据只在授权页输入，agent 不得向用户索要或代填密码、验证码、API Key、API Secret；凭据不进入工具入参（arguments），不写入日志、文档或回答。服务端不保存账号口令，也不以自身名义认证。
- 登录成功后，API 服务签发的 x-token 仅保存在 MCP 服务端进程内存中，并绑定到当前 `Mcp-Session-Id` 会话；客户端不持有、也不需要传递该 token，后续同一会话的调用自动沿用。
- 当部署开启 `auth.enabled` 时，授权页挂载在 `auth.path-prefix`（默认 `/mcp-auth`）。无绑定登录的工具调用：协商 MCP 2025-11-25 且声明 `capabilities.elicitation.url` 的客户端会收到官方 JSON-RPC 错误 `-32042`（URL elicitation required），其 `data.elicitations[]` 为 `mode:"url"` 的授权页引导（含 `url` 与 `elicitationId`）。客户端应按规范引导用户在浏览器打开该链接，使用海姆达尔账号或个人 API Key 登录；登录完成后以同一 `Mcp-Session-Id` 会话重试原工具调用，即可自动沿用已绑定凭据。`notifications/elicitation/complete` 在规范中为可选（MAY），本服务暂不发送，需由客户端或用户手动重试原调用。
- 其它客户端（未协商 2025-11-25 或未声明 URL elicitation 能力，包括仅声明 form 能力）会收到工具错误帧 `140105`，其 `content` 文本中**携带一次性授权页链接**（`<public-base-url>/mcp-auth/authorize?eid=...`，有效期 `pending-ttl` 默认 5 分钟）。agent 应把该链接原样展示给用户，说明需要在浏览器中登录海姆达尔（可用海姆达尔账号或个人 API Key）；待用户确认完成后重试原工具调用即可（无需重发新请求，pending 链接可复用）。不要向用户索要密码、验证码、API Key 或 API Secret，也不要把链接改写或转发到其它渠道以外的地方。
- `resources/read` 依赖会话已通过授权页登录并绑定凭据；若会话尚未绑定，会得到协议错误（`140101` 对应语义），应先通过工具调用完成授权页登录后重试。
- prompt `diagnose_proxy_connectivity` 为静态内容，无需凭据即可获取。

### 能力开关与裁剪

| 配置键 | 默认 | 作用 |
|---|---|---|
| `methods.read-enabled` | `true` | 挂载 14 个读工具、4 个资源与 1 个 prompt |
| `methods.write-enabled` | `false` | 挂载写工具（9 个配置写工具与高权限命令工具所在组） |
| `methods.high-privileged-enabled` | `false` | 挂载 `web_server_bin_cmd_exec`；它是写工具子集，`write-enabled=false` 时无效 |
| `methods.require-confirm` | `true` | 写工具必须携带 `confirm=true` |
| `methods.enabled` / `methods.disabled` | 空 | 名称白名单 / 黑名单（空表示不限定） |

裁剪优先级（先命中者生效）：`Disabled` 声明 > `methods.disabled` > `methods.enabled` > 读/写开关 > 高权限开关。被裁剪的方法不会出现在 list 结果中；`tools/call` 调用它会表现为未知工具（协议错误，而不是 `IsError` 工具错误帧）。遇到未启用/未暴露的能力只能降级并如实告知用户，不得反复重试绕过，也不得伪造结果。

当前声明中处于 postponed disabled 状态、永不注册的 7 个工具名：`group_create`、`group_update`、`group_delete`、`host_create`、`host_update`、`host_delete`、`web_server_log_watcher`。

## 核心概念

### 目标三元组

定向工具都通过扁平字段定位一台 Web 服务器：

- `group_id`（整数，可省略）、`host_id`（整数，可省略）、`server_name`（字符串，必填，nginx server 名）。
- 来源：`web_server_config_get_options` 返回的 `options` 树（`GroupMetaView{label,value,children}` → `HostMetaView{label,value,children}` → `WebServerMetaView{label,value}`），或资源 `heimdallr://web-servers`。
- 编排时优先传完整三元组，避免同名 server 歧义；`server_name` 为空会被拒绝（`140201`，原因 `the web server name must not be empty`）。

### 上下文位置与配置文件名

- 位置对象：`{"config": "<配置文件名，如 nginx.conf>", "context_pos_path": [<索引路径>]}`。
- `context_pos_path` 是上下文在配置树各层级的子节点索引；空数组（或省略）表示文件/上下文根。
- `config` 在上下文读工具和绝大多数写工具中必填，为空会被拒绝（`140201`，提示先用读工具读取配置树）。
- 注意：搜索与统计响应中的位置视图使用 kebab-case（`config` + `context-pos-path`，统计条目为 `context-pos`）；传入 MCP 工具时必须改写为 snake_case 的 `context_pos_path`。

### 配置指纹（original_fingerprints）

- `web_server_config_get` 响应返回 `original-fingerprints`（`map[string]string`，配置解析所依据文件的指纹）。
- 写工具入参字段名为 snake_case 的 `original_fingerprints`，必须原样回传最近一次 `web_server_config_get` 的 `original-fingerprints`；后端据此拒绝覆盖调用方未见过的并发变更。
- 上下文读工具（`web_server_config_get_context_text_lines`、`web_server_config_get_included`、`web_server_config_search_context_positions`）的 `original_fingerprints` 可省略，服务端会自动读取当前指纹补齐。

### 确认与写响应

- 所有写工具（9 个配置写工具 + `web_server_bin_cmd_exec`）在 `methods.require-confirm=true` 时必须传 `confirm: true`。schema 中 `confirm` 可选，是为了让未确认调用能到达服务并返回可操作的 `140202` 错误；**只能在向用户说明变更内容并取得同意后**才传 `confirm: true`。
- 配置写工具响应固定为 `{"server-name": "...", "operation": "<操作名>", "succeeded": true, "message": "the configuration change was applied, read the configuration again to confirm it"}`。
- 9 个配置写工具的 `operation` 名：`insert-with-clone`、`insert-with-new`、`remove`、`update-config`、`modify-context-value`、`modify-with-clone`、`change-enabled-state`、`modify-with-new`、`move`。
- 写成功后必须重读：重新调用 `web_server_config_get` 获取新的配置树与新的 `original-fingerprints` 并核对变更；后续任何写操作都要使用这份新指纹。

### 上下文启停（enabled / disabled）

- 配置树节点带启用状态：启用的上下文写入配置文件生效，禁用的上下文保留但不生效。`web_server_config_change_enabled_state` 通过 `enabled: true/false` 切换。

### 连通性状态与结果元数据

- 统计视图中的 `tcp-connectivity` / `udp-connectivity`：`0` 未知、`1` 可达、`2` 不可达。`proxy-protocol` 为 `TCP/UDP` 时需同时解读 TCP 与 UDP 两个状态；`resolve-err` 非空表示域名解析失败，应先报告解析错误。
- 成功响应 `_meta` 含 `server`（服务名）；`web_server_statistics_connectivity_check` 额外含 `cached`（是否来自缓存）、`stale`（是否处于过期容忍窗口）、`checked-at`（实际探测时间，RFC3339 UTC）。
- 连通性缓存默认开启（`connectivity.enabled=true`），成功结果默认 TTL 30s、失败 TTL 5s；同一目标的真实探测受最小间隔限制（默认 5s，跨调用方计数），并发上限默认 4；配置写成功后相关服务的缓存自动失效（`invalidate-on-write=true`）。

### 错误帧

工具级失败返回 `IsError: true` 的结果：`content` 为可读文本，格式 `<tool> failed: <描述> (code <namespace>:<数字码>). <原因链，多个原因以 " | " 连接>`；`_meta` 携带：

| 键 | 含义 |
|---|---|
| `error-code` | 数字错误码（命名空间 `Heimdallr`） |
| `error-namespace` | 错误码命名空间，固定 `Heimdallr` |
| `error-reference` | 错误码文档引用 |
| `retryable` | 是否可重试（HTTP 408/429/503 对应的错误为 `true`） |
| `retry-after` | 建议重试延迟（仅限流类错误携带，如 `140301`） |

常用错误码与处理：

| 码 | 含义 | 编排处理 |
|---|---|---|
| `140101` / `140102` / `140103` | 未登录 / 登录凭据失效 / 登录凭据过期 | 引导用户通过授权页登录（海姆达尔账号或个人 API Key）后重试；不要用同一失效凭据重复调用，也不要向用户索要密码、验证码、API Key 或 API Secret |
| `140104` | 无操作权限（Casbin） | 告知用户联系管理员授权，不绕过 |
| `140105` | 需要先完成登录（不支持 `-32042` URL elicitation 的客户端降级路径） | 把错误信息中的授权页链接展示给用户，待用户在浏览器登录（海姆达尔账号或个人 API Key）完成后重试原调用；不索要或代填密码、验证码、API Key 或 API Secret |
| `140201` | 入参非法 | 读取原因链修正参数后重试 |
| `140202` | 写操作未确认 | 征得用户同意后携带 `confirm: true` 重新调用 |
| `140301` | 探测被限流（429） | 按 `retry-after` 等待后重试一次 |
| `140401` / `140402` | 后端错误 / 后端不可用（503） | 可重试时按退避最多重试一次；仍失败则如实报告 |
| `140001` | 未归类的未知错误（500） | 报告错误细节，不盲目重试 |

### prompt 与资源

- Prompt `diagnose_proxy_connectivity`：静态诊断指引，无需凭据；按 `get_options` → `get_proxy_service_info` → `connectivity_check` →（失败时）`web_server_config_get` 的顺序区分“上游不可达”与“proxy_pass 配置错误”，不直接改配置。
- 资源（`application/json`，需会话已通过授权页登录绑定凭据；无参数分页，最多返回前 100 条，条数超限时改用对应 list 工具分页）：
  - `heimdallr://agents`：agent 清单（分组→主机→agent 上报信息），对应读工具 `agent_info_get`。
  - `heimdallr://groups`：清单中的分组（前 100 条），对应读工具 `group_list` / `group_get`。
  - `heimdallr://hosts`：清单中的主机（前 100 条，永不包含主机 agent token），对应读工具 `host_list` / `host_get`。
  - `heimdallr://web-servers`：分组→主机→Web 服务器树（定向工具的目标来源），对应读工具 `web_server_config_get_options`。

## 通用编排环

1. **发现目标**：调用 `web_server_config_get_options`（或读取 `heimdallr://web-servers`），确定 `group_id` / `host_id` / `server_name`。
2. **读取状态**：按需读取配置文本、解析树、上下文文本、include、搜索结果或统计数据；写操作前必须先 `web_server_config_get` 拿到配置树与 `original-fingerprints`。
3. **构造参数**：按位置（`{config, context_pos_path}`）、动作字段与 `new_context` 构造请求；所有入参使用 snake_case；字段来源见各 references 的字段映射。
4. **前置校验**：目标非空、`config` 非空、上下文类型合法（值编辑不用于容器类型）、开关与权限满足（写/高权限）、指纹为最新。
5. **执行**：读工具直接调用；写工具先向用户说明将要发生的变更并取得确认，再传 `confirm: true` 调用；一次只做一个变更。
6. **结果确认**：检查 `IsError`；成功时核对写响应的 `operation`、`succeeded` 与固定 `message`。
7. **写后重读**：写成功后重新 `web_server_config_get` 获取新指纹并核对变更；需要生效时再确认并执行重载；写成功后统计缓存自动失效，再次检查连通性会重新探测。
8. **失败回退**：指纹冲突/过期 → 重新 `web_server_config_get` 并重新征求确认；`retryable=true` → 按 `retry-after`（无则退避）最多重试一次；未启用/未暴露 → 降级并如实报告。

## 页面能力与 MCP 工具路由

前端页面位于 `web/src/view/hmdrView/`，下表把页面操作映射为 MCP 编排（工具名均为 `tools/call` 名称）：

| 前端页面/操作 | MCP 工具 | 编排与降级 |
|---|---|---|
| `hmdr_conf` 目标选择、原始配置文本 | `web_server_config_get_options`、`web_server_config_get_text_lines` | 先 `get_options` 取三元组，再按需读取文本；详见 [conf-view](references/conf-view.md) |
| `hmdr_conf_struct` 树查看、搜索、include、上下文文本 | `web_server_config_get`、`web_server_config_get_context_text_lines`、`web_server_config_get_included`、`web_server_config_search_context_positions` | 读操作，无需指纹与 confirm；详见 [conf-view](references/conf-view.md) |
| `hmdr_conf_struct` / 编辑页：启停、编辑值、删除、拖拽（移动/克隆）、creator 新建、覆盖 | 上述读工具 + `web_server_config_change_enabled_state`、`web_server_config_modify_context_value`、`web_server_config_remove`、`web_server_config_move`、`web_server_config_insert_with_clone`、`web_server_config_modify_with_clone`、`web_server_config_insert_with_new`、`web_server_config_modify_with_new` | 每次写前取指纹、用户确认后 `confirm: true`、写后重读刷新指纹；详见 [conf-struct](references/conf-struct.md) |
| 整份配置替换（前端未封装） | `web_server_config_update_config` | MCP 额外能力；仅在用户明确要求全量替换并知晓风险时使用 |
| 配置重载按钮（`webServerReloadButton`） | `web_server_bin_cmd_exec`（`args: ["-s","reload"]`） | 需 `high-privileged-enabled` 与 `confirm: true`；未开启时降级为提示使用页面重载或联系管理员，不绕过 |
| `hmdr_log` 实时日志 | 未暴露：`web_server_log_watcher` 为 postponed disabled | 降级：告知用户当前 MCP 无日志工具；经用户同意可用非 MCP 的 WebSocket 直连 `/hmdrWebSocket/ws` 或使用前端页面；详见 [log](references/log.md) |
| `hmdr_statistics` 代理清单、连通性检查、导出 Excel | `web_server_statistics_get_proxy_service_info`、`web_server_statistics_connectivity_check`、`web_server_statistics_export_proxy_service_info` | 完整暴露；导出返回 base64 工作簿，由 agent 落盘；详见 [statistics](references/statistics.md) |

未暴露的工具名（不得调用或伪造结果）：`group_create`、`group_update`、`group_delete`、`host_create`、`host_update`、`host_delete`、`web_server_log_watcher`。

## 通用安全规则

- **只读优先**：能用读工具回答的问题不改配置；写操作只在用户明确要求时进行。
- **一次一写**：一次调用只做一个变更；每次写完都重读并确认，再考虑下一步。
- **不绕过开关**：能力未启用/未暴露时降级说明，不尝试调用 disabled 名称、不伪造结果。
- **凭据不外泄**：登录凭据（账号密码、验证码、API Key、API Secret）只在授权页输入，不向用户索要或代填，不写进 arguments、不输出到回答、日志或文件；API 服务签发的 x-token 仅存 MCP 服务端内存并绑定当前会话，客户端不持有不传递。
- **谨慎高危**：`web_server_config_update_config` 全量替换与 `web_server_bin_cmd_exec`（尤其 reload）需明确告知影响并取得用户同意；不擅自修改生产配置。
- **大响应与落盘**：base64 工作簿等大响应注意上下文占用，按响应 `file-name` 直接落盘后再向用户报告路径。
- **如实报告**：区分“工具级失败”（`IsError` 错误帧）与“能力未启用/未暴露”（未知工具/不在列表）；失败时给出错误码、原因与建议，不隐瞒。

## 参考文档（按需阅读）

- [references/conf-view.md](references/conf-view.md)：配置只读查看（`hmdr_conf` 与配置读工具）。
- [references/conf-struct.md](references/conf-struct.md)：配置结构查看与编辑（`hmdr_conf_struct`、编辑页、重载）。
- [references/log.md](references/log.md)：实时日志（`hmdr_log`）的 MCP 现状与 WebSocket 降级方案。
- [references/statistics.md](references/statistics.md)：代理服务统计与连通性检查（`hmdr_statistics`）。
