# Agent Skills：Heimdallr MCP 编排

本目录面向**仓库外部**的 agent：读者通过 MCP 客户端连接本仓库部署的 `hmdr_mcp` 服务，按这里的编排文档调用工具完成 Heimdallr（海姆达尔）的 nginx 配置查看与编辑、代理服务统计与连通性检查、配置重载及日志查看降级。

本目录不是特定 IDE 的内部 skill，不依赖任何自动发现机制或私有配置；它采用可移植的 Agent Skills 目录惯例（`SKILL.md` + `references/`），与面向人的产品指南（`docs/guide/zh-CN/`）并列存放于 `docs/` 下，随代码版本化。

## 清单

| Skill | 版本 | 入口 | 主题 | 适用场景 |
|---|---|---|---|---|
| `heimdallr-mcp-ops` | `0.2.0` | [`heimdallr-mcp-ops/SKILL.md`](heimdallr-mcp-ops/SKILL.md) | hmdr_mcp 通用编排协议、核心概念、能力路由与安全规则 | 通过 MCP 客户端连接 hmdr_mcp 的外部 agent |
| ↳ reference | — | [`heimdallr-mcp-ops/references/conf-view.md`](heimdallr-mcp-ops/references/conf-view.md) | 配置只读查看（对应 `hmdr_conf`） | 读取原始配置、解析树、上下文文本、include、搜索 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/conf-struct.md`](heimdallr-mcp-ops/references/conf-struct.md) | 配置结构查看与编辑（对应 `hmdr_conf_struct` 与重载按钮） | 启停、编辑、删除、移动/克隆、新建/覆盖、整份替换、重载 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/statistics.md`](heimdallr-mcp-ops/references/statistics.md) | 代理统计与连通性检查（对应 `hmdr_statistics`） | 查询代理服务清单、行级连通性检查、导出工作簿 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/log.md`](heimdallr-mcp-ops/references/log.md) | 实时日志查看的 MCP 现状与降级方案（对应 `hmdr_log`） | 日志工具未暴露时的如实说明与 WS 降级 |

机器可读清单见 [`manifest.json`](manifest.json)（`schema_version: 1`）：其中 `skills[0]` 含 `name`、`version`、`description`、`entry`、`references[]` 与 `target`（目标 MCP 服务描述、传输方式、端点路径、默认端口、认证方案）。

## 目标服务与连接前置

目标服务为 Heimdallr `hmdr_mcp`（默认 `mcp.server-name: heimdallr-mcp`，`mcp.server-version: 0.1.0`）。

### 端点

| 配置键 | 默认/示例 | 说明 |
|---|---|---|
| `mcp.mcp-path` | `/mcp` | Streamable HTTP 端点路径 |
| `insecure.bind-port` | `8890` | 默认监听端口 |
| `insecure.bind-address` | 以部署配置为准 | 仓库 `mcp.yaml.example` 示例为 `0.0.0.0`，`mcp.e2e.yaml` 示例为 `127.0.0.1` |

实际连接地址（scheme/host/port）由部署配置决定，文档不写死环境地址。业务端反代部署时可使用 `mcp.ingress.path-prefix` 挂在子路径下。

连接后先 `initialize` 并读取服务端 `instructions`，再通过 `tools/list`、`resources/list`、`prompts/list` 确认当前部署实际启用的能力（能力可被配置裁剪）。

### 认证

- 登录通过 MCP 服务的授权页完成，支持海姆达尔账号密码 + 验证码或个人 API Key / API Secret；登录凭据只在授权页输入，agent 不向用户索要或代填密码、验证码、API Key、API Secret，也不写入工具入参、日志、文档或输出。
- 登录成功后 API 服务签发的 x-token 仅保存在 MCP 服务端进程内存并绑定当前 `Mcp-Session-Id` 会话，客户端不持有不传递；同一会话的后续调用自动沿用。
- `auth.enabled` 默认 `false`；开启后授权页挂载在 `auth.path-prefix`（默认 `/mcp-auth`）。无绑定登录的工具调用：协商 MCP 2025-11-25 且声明 `capabilities.elicitation.url` 的客户端会收到官方 JSON-RPC 错误 `-32042`（URL elicitation required，`data.elicitations` 携带 `mode:"url"` 的授权页引导及 `elicitationId`），客户端应引导用户在浏览器打开该链接，使用海姆达尔账号或个人 API Key 登录，登录完成后以同一 `Mcp-Session-Id` 会话重试原工具调用。`notifications/elicitation/complete` 在规范中为可选（MAY），服务端暂不发送，需由客户端或用户手动重试。
- 其它客户端（未协商 2025-11-25 或未声明 URL elicitation 能力）会收到工具错误帧 `140105`，其 `content` 文本携带一次性授权页链接（有效期 `pending-ttl` 默认 5 分钟）；agent 应把链接展示给用户，待浏览器登录（海姆达尔账号或个人 API Key）完成后重试原调用，不索要或代填任何凭据。
- `resources/read` 依赖会话已通过授权页登录绑定凭据；prompt 为静态内容无需凭据。

### 能力开关与默认值

| 配置键 | 默认 | 作用 |
|---|---|---|
| `methods.read-enabled` | `true` | 14 个读工具、4 个资源、1 个 prompt |
| `methods.write-enabled` | `false` | 9 个配置写工具与高权限命令工具所在组 |
| `methods.high-privileged-enabled` | `false` | `web_server_bin_cmd_exec`（写工具子集） |
| `methods.require-confirm` | `true` | 写工具必须 `confirm: true` |
| `methods.enabled` / `methods.disabled` | 空 | 名称白名单 / 黑名单 |

裁剪优先级：`Disabled` 声明 > `methods.disabled` > `methods.enabled` > 读/写开关 > 高权限开关。7 个 postponed disabled 工具永不注册：`group_create`、`group_update`、`group_delete`、`host_create`、`host_update`、`host_delete`、`web_server_log_watcher`。

### 可用资源与 prompt

- 资源（`application/json`，需会话已通过授权页登录绑定凭据，无参数分页最多返回前 100 条）：`heimdallr://agents`、`heimdallr://groups`、`heimdallr://hosts`、`heimdallr://web-servers`。
- Prompt：`diagnose_proxy_connectivity`（静态诊断指引，无需凭据）。

## 导入与发现方式

1. **人工阅读**：从本 README 进入，按清单表选择 `SKILL.md` 或对应 reference。
2. **目录导入（Agent Skills 兼容）**：具备 Agent Skills 目录约定的外部客户端可直接导入 [`heimdallr-mcp-ops/`](heimdallr-mcp-ops/) 目录（复制、挂载或作为上下文附件）。`SKILL.md` 仅一级链接到 `references/` 下的 4 篇文档。
3. **机器发现**：程序/自动化读取 [`manifest.json`](manifest.json) 获取 skill 名称、版本、入口、references 列表与目标 MCP 服务描述。
4. 本目录不依赖 IDE 自动发现；未修改仓库根目录的 README、`AGENTS.md` 或 `.gitignore`。

## 权威来源

本目录是编排说明，工具名、入参/出参 schema、描述与固定响应文案以服务端契约为准：

- Golden 契约：`server/internal/hmdr_mcp/transport/v1/testdata/tools_contract.json`（24 个启用工具的完整入参/出参 schema，含中英文描述）。
- 工具注册与裁剪：`server/internal/hmdr_mcp/transport/v1/register.go`、`definitions.go`、`options/options.go`。
- Wire 结构与视图：`server/internal/hmdr_mcp/transport/v1/wire/*.go`（`views.go` 为响应视图字段）。
- 业务基准：前端页面 `web/src/view/hmdrView/`（`hmdr_conf`、`hmdr_conf_struct`、`hmdr_log`、`hmdr_statistics` 及 `component/`）。
- 默认配置示例：`server/resource/mcp/mcp.yaml.example`。

当文档与 `tools_contract.json` 冲突时，以 `tools_contract.json` 与源码为准，并按下方维护约定更新文档。

## 版本与维护约定

### 版本规则

- `SKILL.md` frontmatter 的 `version` 与 `manifest.json` 中 `skills[0].version` 保持同步，遵循语义化版本。
- 工具启用/新增/移除、工具入参或响应字段变化、编排流程变化：升 **minor**（`0.x.0`）。
- 仅文字、示例、措辞修正，不涉及工具契约与流程：升 **patch**（`0.0.x`）。

### 同步触发

以下任一变化发生时，必须同步更新本目录并检查受影响文档：

- `server/internal/hmdr_mcp/transport/v1/definitions.go`（工具描述与注册）；
- `server/internal/hmdr_mcp/transport/v1/register.go`（工具/资源/prompt 注册、postponed disabled 声明）；
- `server/internal/hmdr_mcp/transport/v1/wire/*.go`（入参/出参字段与描述）；
- `server/internal/hmdr_mcp/transport/v1/testdata/tools_contract.json`（golden 契约）；
- 前端 `web/src/view/hmdrView/` 四页面操作语义变化；
- `server/internal/hmdr_mcp/options/`（默认开关、认证、连通性缓存参数）；
- 日志 WebSocket 协议（`server/internal/hmdr_api/controller/v1/web_server_log_watcher/watch.go`）。

### 更新检查清单

- [ ] 工具名全部属于 `definitions.go` 的 24 个启用工具，或明确标注为未暴露/disabled；
- [ ] 入参字段一律 snake_case（`server_name`、`context_pos_path`、`original_fingerprints`、`new_context`、`moved_context`、`clone_context`、`disable_the_target`、`enabled`、`data`、`args`）；
- [ ] 响应字段与 `wire/views.go`、`wire/web_server_config_write.go`、`wire/web_server_bin_cmd.go`、`wire/web_server_statistics.go` 一致（含 kebab-case 响应字段与 `_meta` 的 `checked-at`、`error-code` 等）；
- [ ] 写响应的 9 个 `operation` 名、固定 `message`、`confirm` 与 `140202` 语义一致；
- [ ] 连通性状态码 0/1/2、`_meta` 的 `server`/`cached`/`stale`/`checked-at` 与源码一致；
- [ ] `web_server_log_watcher` 仍为 disabled 时保留降级说明；若启用则更新 `log.md`、`SKILL.md` 路由表与版本；
- [ ] `SKILL.md` 少于 500 行，references 全部为一级链接；
- [ ] `manifest.json` 为合法 JSON，`name`/`version` 与 `SKILL.md` 一致，路径存在；
- [ ] 文档中无具体日期、无写死的环境地址/IP（WS 示例仅使用占位 `<hmdr-host>` 并注明来源部署项 `VUE_APP_WS`）、无凭据/账号信息。

### 内容约束

- 文档不写具体日期，不写死环境地址或 IP，不包含凭据与账号信息。
- 连接地址与凭据以部署配置为准；WS 降级地址来源于部署配置项 `VUE_APP_WS`。
- 示例中的 IP 仅可使用 RFC 5737 文档保留地址或占位符；域名、分组名使用 `group-a`/`web-a` 等占位名。
- 所有 MCP 入参与示例必须使用 snake_case，不出现前端 HTTP 的 `srv_name`/`context-pos-path` 等字段名（除非在字段差异对照中说明）。
- 工具名与字段名保持英文原文，不翻译。
