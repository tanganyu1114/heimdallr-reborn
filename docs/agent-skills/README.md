# Agent Skills：Heimdallr MCP 编排

本目录面向**仓库外部**的 agent：读者通过 MCP 客户端连接本仓库部署的 `hmdr_mcp` 服务，按这里的编排文档调用工具完成 Heimdallr（海姆达尔）的 nginx 配置查看与编辑、代理服务统计与连通性检查、配置重载及日志查看降级。

本目录不是特定 IDE 的内部 skill，不依赖任何自动发现机制或私有配置；它采用可移植的 Agent Skills 目录惯例（`SKILL.md` + `references/`），与面向人的产品指南（`docs/guide/zh-CN/`）并列存放于 `docs/` 下，随代码版本化。

## 清单

| Skill | 版本 | 入口 | 主题 | 适用场景 |
|---|---|---|---|---|
| `heimdallr-mcp-ops` | `0.3.2` | [`heimdallr-mcp-ops/SKILL.md`](heimdallr-mcp-ops/SKILL.md) | hmdr_mcp 通用编排协议、核心概念、能力路由、安全规则与可视化展示规范（配置文件全量展示、配置上下文双视图） | 通过 MCP 客户端连接 hmdr_mcp 的外部 agent |
| ↳ reference | — | [`heimdallr-mcp-ops/references/conf-view.md`](heimdallr-mcp-ops/references/conf-view.md) | 配置文件展示（对应 `hmdr_conf`）：递归、只读、全量展示 nginx 原生序列化配置文本，非配置结构树 | 整份原生配置文本的全量只读查看 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/conf-struct.md`](heimdallr-mcp-ops/references/conf-struct.md) | 配置结构展示与配置编辑（对应 `hmdr_conf_struct` 只读/读写模式、编辑页与重载按钮） | 结构化只读查看（配置树、搜索、include、上下文文本、双视图）、启停、编辑、删除、移动/克隆、新建/覆盖、整份替换、重载 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/statistics.md`](heimdallr-mcp-ops/references/statistics.md) | 代理统计与连通性检查（对应 `hmdr_statistics`） | 查询代理服务清单、行级连通性检查、导出工作簿 |
| ↳ reference | — | [`heimdallr-mcp-ops/references/log.md`](heimdallr-mcp-ops/references/log.md) | 实时日志查看的 MCP 现状与降级方案（对应 `hmdr_log`） | 日志工具未暴露时的如实说明与 WS 降级 |

机器可读清单见 [`manifest.json`](manifest.json)（`schema_version: 1`）：其中 `skills[0]` 含 `name`、`version`、`description`、`entry`、`references[]` 与 `target`（目标 MCP 服务描述、传输方式、端点路径、默认端口、认证方案）。

## 目标服务与连接前置

目标服务为 Heimdallr `hmdr_mcp`（默认 `mcp.server-name: heimdallr-mcp`，`mcp.server-version: 0.1.0`）。完整协议、认证交互、能力开关与降级细节以 [SKILL.md](heimdallr-mcp-ops/SKILL.md) 为准，此处仅保留接入入口：

- **连接与发现**：Streamable HTTP，默认路径 `mcp.mcp-path=/mcp`、端口 `insecure.bind-port=8890`；监听地址与反代子路径（`insecure.bind-address`、`mcp.ingress.path-prefix`）由部署配置决定，不在文档中写死。连接后先 `initialize` 并读取服务端 `instructions`，再通过 list 接口确认当前实际启用的能力。
- **认证与能力**：授权页登录与凭据规则见 SKILL.md“认证（登录与凭据）”；能力开关默认值与裁剪、资源/prompt、disabled 工具清单见 SKILL.md“能力开关与裁剪”“prompt 与资源”。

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
- 业务基准：前端页面 `web/src/view/hmdrView/`（`hmdr_conf` 配置文件展示、`hmdr_conf_struct` 配置结构展示与配置编辑、`hmdr_log`、`hmdr_statistics` 及 `component/`）。
- 默认配置示例：`server/resource/mcp/mcp.yaml.example`。

当文档与 `tools_contract.json` 冲突时，以 `tools_contract.json` 与源码为准，并按下方维护约定更新文档。

## 版本与维护约定

### 版本规则

- `SKILL.md` frontmatter 的 `version` 与 `manifest.json` 中 `skills[0].version` 保持同步，遵循语义化版本。`version` 是仓库自定义的 frontmatter 扩展字段（Agent Skills 基础规范仅要求 `name` 与 `description`），用于与本 README 和 `manifest.json` 的版本追踪；不识别该字段的客户端可安全忽略。
- 工具启用/新增/移除、工具入参或响应字段变化、编排流程变化：升 **minor**（`0.x.0`）。
- 仅文字、示例、措辞修正，不涉及工具契约与流程：升 **patch**（`0.0.x`）。

### 同步触发

上述“权威来源”中任一文件或前端页面操作语义变化时，必须同步更新本目录并检查受影响文档，重点包括：

- 工具描述、注册、裁剪与默认开关（`definitions.go`、`register.go`、`options/`）；
- 入参/出参字段、wire 视图与 golden 契约（`wire/*.go`、`tools_contract.json`）；
- 前端 `web/src/view/hmdrView/` 四页面操作语义；
- 日志 WebSocket 协议（`.../web_server_log_watcher/watch.go`）。

### 更新检查清单

- [ ] 工具名全部属于 `definitions.go` 的 24 个启用工具，或明确标注为未暴露/disabled；
- [ ] 入参字段一律 snake_case，且属于“内容约束”列出的字段名；
- [ ] 响应字段与 `wire/views.go`、`wire/web_server_config_write.go`、`wire/web_server_bin_cmd.go`、`wire/web_server_statistics.go` 一致（含 kebab-case 响应字段与 `_meta` 的 `checked-at`、`error-code` 等）；
- [ ] 写响应的 9 个 `operation` 名、固定 `message`、`confirm` 与 `140202` 语义一致；
- [ ] 连通性状态码 0/1/2、`_meta` 的 `server`/`cached`/`stale`/`checked-at` 与源码一致；
- [ ] 页面归属、只读语义与双视图规范与 SKILL.md 一致（`conf-view` 对应配置文件展示，非配置结构树、不使用双视图；`conf-struct` 同时覆盖只读模式与读写模式；双视图仅属 `conf-struct`，无需 `confirm` 与预先指纹）；
- [ ] `web_server_log_watcher` 仍为 disabled 时保留降级说明；若启用则更新 `log.md`、`SKILL.md` 路由表与版本；
- [ ] `SKILL.md` 少于 500 行，references 全部为一级链接；
- [ ] `manifest.json` 为合法 JSON，`name`/`version`/`description` 与 `SKILL.md` 一致，路径存在；
- [ ] 文档中无具体日期、写死环境地址/IP、凭据/账号信息，示例占位符合“内容约束”。

### 内容约束

- 文档不写具体日期，不写死环境地址或 IP，不包含凭据与账号信息；连接地址与凭据以部署配置为准。
- WS 降级地址来源于部署配置项 `VUE_APP_WS`，示例仅使用占位 `<hmdr-host>` 并注明来源。
- 示例中的 IP 仅可使用 RFC 5737 文档保留地址或占位符；域名、分组名使用 `group-a`/`web-a` 等占位名。
- MCP 入参与示例一律使用 snake_case：`server_name`、`context_pos_path`、`original_fingerprints`、`new_context`、`moved_context`、`clone_context`、`disable_the_target`、`enabled`、`data`、`args`；不出现前端 HTTP 的 `srv_name`、`context-pos-path` 等字段名（字段差异对照除外）。
- 工具名与字段名保持英文原文，不翻译。
