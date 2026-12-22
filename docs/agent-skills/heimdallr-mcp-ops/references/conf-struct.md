# 配置结构展示与配置编辑（conf-struct）

## 功能说明

对应前端 `hmdr_conf_struct` 的两个页面模式：

- **配置结构展示**（`hmdr_conf_struct/index.vue` 默认 `config-struct-editable=false`，只读模式）：基于 bifrost 反序列化能力对配置进行结构化只读展示，包括配置文件名/路径树、上下文结构树（启用/禁用状态、注释、代理摘要）、搜索上下文、展开 include 与查看选中节点的配置文本。
- **配置编辑**（`hmdr_conf_struct/edit_page.vue` 复用 `index.vue` 并设 `config-struct-editable=true`，读写模式）：在同一配置结构树上执行启用/禁用、编辑值、删除、拖拽移动/克隆、通过 creator 新建或覆盖、整份替换与配置重载；重载按钮见 `webServerReloadButton.vue`。

本文件覆盖 4 个配置只读工具（`Group=read`，默认启用）以及 9 个配置写工具（`Group=write`，需 `methods.write-enabled=true`）和 1 个高权限命令工具（`web_server_bin_cmd_exec`，另需 `methods.high-privileged-enabled=true`）；写工具默认受 `methods.require-confirm=true` 约束。只读工具服务于配置结构展示（只读模式），也用于配置编辑（读写模式）加载结构树、定位与查看节点详情。本文件不覆盖“配置文件展示”（`conf-view`，整份 nginx 原生配置文本的递归、只读、全量展示，不是 bifrost 配置结构树），见 [conf-view](conf-view.md)。

页面操作说明：“读”操作在配置结构展示与配置编辑均可用；“写”操作与配置重载仅在配置编辑（读写模式）页面提供；整份配置替换为 MCP 额外能力（前端未封装）。

## 页面操作与 MCP 编排映射

| 前端操作 | MCP 工具 | 类型 |
|---|---|---|
| 查看配置树（加载 `get-conf-struct`） | `web_server_config_get` | 读 |
| 搜索上下文 | `web_server_config_search_context_positions` | 读 |
| 展开 include | `web_server_config_get_included` | 读 |
| 查看节点文本 | `web_server_config_get_context_text_lines` | 读 |
| 启用/禁用开关 | `web_server_config_change_enabled_state` | 写 |
| 编辑节点值 | `web_server_config_modify_context_value` | 写 |
| 删除节点 | `web_server_config_remove` | 写 |
| 拖拽移动（mv） | `web_server_config_move` | 写 |
| 拖拽复制（cp） | `web_server_config_insert_with_clone` | 写 |
| 覆盖为另一个上下文的副本 | `web_server_config_modify_with_clone` | 写 |
| 从 creator 拖入新建 | `web_server_config_insert_with_new` | 写 |
| 用 creator 覆盖已有节点 | `web_server_config_modify_with_new` | 写 |
| 整份替换（前端未封装） | `web_server_config_update_config` | 写 |
| 配置重载按钮 | `web_server_bin_cmd_exec` | 高权限写 |

说明：除 `web_server_bin_cmd_exec` 外，以上写工具均需在顶层携带目标三元组（`group_id`、`host_id`、`server_name`）、`original_fingerprints` 与 `confirm: true`。

配置上下文双视图切换（承载于配置结构展示与配置编辑）与配置树展示模板见下文“配置上下文双视图切换（对齐 hmdr_conf_struct）”；四个配置读工具的只读语义见下文“只读语义边界”。

## 关键概念

### 配置树（config）

`web_server_config_get` 返回的 `config` 是后端解析树，形如：

```json
{
  "main-config": "nginx.conf",
  "configs": {
    "nginx.conf": {
      "enabled": true,
      "context-type": "config",
      "value": "nginx.conf",
      "params": []
    }
  }
}
```

（示例省略了 `params` 中的子节点。）

节点字段为 kebab-case：`enabled`、`context-type`、`value`、`params`（子节点）。写请求的 `new_context` 节点为 snake_case：`enabled`、`context_type`、`context_value`、`children`；两者需手工转换，不能把树节点原样提交。

### 上下文位置（position）

- `position` = `{"config": "<配置文件名>", "context_pos_path": [<索引路径>]}`；`config` 与 `context_pos_path` 均为必填字段，缺任一项会在 MCP schema 层以协议级 `InvalidParams`（`-32602`）被拒绝。
- `context_pos_path` 是节点在每层 `params` 中的下标序列；字段必填、不可省略。上下文文本读取与搜索起始位置中，空数组 `[]` 表示文件根；写工具要求非空路径（`web_server_config_change_enabled_state` 除外），传入空数组会被后端拒绝。
- 例：`params[8].params[12].params[0]` 对应 `context_pos_path: [8, 12, 0]`。
- `position`、`moved_context`、`clone_context` 以及 `starting_position_list[]` 中的每个位置对象都遵循同一 `{config, context_pos_path}` 必填规则；`config` 不能为空字符串：上下文读工具与多数写工具在服务层以 `140201` 拒绝，其余位置对象由后端按配置文件名解析时拒绝。

### 可编辑值类型（isCtxWithValue）

前端 `hmdr_conf_struct` 只允许编辑值类型节点的值，排除容器类上下文：`events`、`http`、`include`、`server`、`stream`、`types`。编排时对节点执行 `web_server_config_modify_context_value` 前，先确认其 `context-type` 不在该排除列表内（`location`、`if`、`upstream` 等带 `value` 的节点可改；容器节点应改用子操作或覆盖类工具）。

### 指纹（original_fingerprints）

- 来源：`web_server_config_get` 响应的 `original-fingerprints`（`map[string]string`）。
- 写请求字段名为 `original_fingerprints`，必须原样回传最近一次 `web_server_config_get` 的映射；后端据此拒绝覆盖调用方未见过的并发变更。
- 每次写成功后指纹会变化：必须重新 `web_server_config_get` 取新树与新指纹，后续写入一律使用新指纹。
- `web_server_config_update_config` 的 `original_fingerprints` 与 `data` 均为必填，任一为空会被拒绝（`140201`）；`data` 是整份配置树的 JSON 字符串，结构与 `web_server_config_get` 返回的 `config` 相同，不是 nginx 文本。

### 确认（confirm）与写响应

- 写工具的 `confirm` 在 schema 中可选，但运行时必须为 `true`；未确认返回 `140202`，原因：`this tool changes the nginx configuration; repeat the call with confirm=true once the change is intended`。
- 成功响应固定结构：`{"server-name": "...", "operation": "<操作名>", "succeeded": true, "message": "the configuration change was applied, read the configuration again to confirm it"}`。
- 所有写工具 schema 均为 closed object（`additionalProperties: false`）：只能传该工具已声明字段，传入未声明字段会被 schema 拒绝。

### 启用/禁用语义（enabled）

- 启用的上下文写入配置文件生效；禁用的上下文保留在配置树中但不生效（前端以灰色/浅色展示）。
- `web_server_config_change_enabled_state` 用顶层 `enabled: true/false` 切换目标节点状态。
- `new_context.enabled` 默认为 false（字段规则见“new_context（递归结构）”），启用必须显式写 `"enabled": true`；`comment`/`inline_comment` 无启用概念。
- `disable_the_target: true` 表示新插入/覆盖后的上下文以禁用状态写入；它与 `new_context.enabled` 同时存在时，按需只表达一个意图，避免互相矛盾。

## 配置上下文双视图切换（对齐 hmdr_conf_struct）

### 双视图切换机制

同一 nginx 配置上下文存在两种互补数据形态：

- **配置结构**：海姆达尔-彩虹桥（bifrost）将 nginx 配置反序列化后的配置树，来自 `web_server_config_get` 返回的 `config`。
- **配置详情（Nginx 配置文本）**：同一上下文经 nginx 配置语法序列化后的文本行，来自 `web_server_config_get_context_text_lines` 返回的 `lines`。

- 机制名称：`配置上下文双视图切换`；只改变会话内的呈现形态，不改变目标配置、工具调用语义或业务模式，因此不称“模式切换”。
- 成对标签/按钮：`配置结构` 与 `配置详情（Nginx 配置文本）`（界面空间有限时主标签可用 `配置详情`，副标题或提示为 `Nginx 配置文本`）；默认激活 `配置结构`。
- 第二视图不使用“原生数据”“原始文本”等口语化称谓，也不优先使用“序列化文本”（偏实现视角、易联想到 JSON）或泛化的“文本视图”；`配置详情（Nginx 配置文本）` 使用领域术语，明确格式并与 `配置结构` 成对。
- 交互形态：客户端支持标签页/按钮时成对渲染，当前项高亮或标 `（当前）`；仅支持静态 Markdown 时输出视图切换栏，并在下方按固定顺序给出两个带同名标题的区块（`配置结构` 在前、`配置详情（Nginx 配置文本）` 在后）；精简输出可只展示当前激活视图并提示自然语言切换。不得伪造 HTML/JS 控件。
- 切换保持目标三元组、`config`、选中的 `context_pos_path` 与搜索关键字不变；不修改配置，也不触发写操作。切到详情视图时按需调用 `web_server_config_get_context_text_lines`；切回结构视图复用已获取的 `config` 树，配置未变化时不重复调用 `web_server_config_get`。
- 未选中具体节点时：结构视图展示文件清单与顶层树；详情视图对应当前配置文件根（`context_pos_path` 传 `[]`），或先提示用户选择节点，不得擅自选取。
- 本机制承载于“配置结构展示”（只读模式）与“配置编辑”（读写模式）的配置上下文区域，仅适用于 nginx 配置上下文，不适用于代理统计、导出工作簿或日志。
- 与“配置文件展示”（`conf-view`）的边界：`conf-view` 展示的是整份 nginx 原生配置文件的递归、只读、全量数据，不是 bifrost 配置结构树，也不使用本双视图切换；本双视图的 `配置详情（Nginx 配置文本）` 仅表示结构化页面中选中上下文（或当前文件根）的文本形态。

视图适用场景：

| 视图 | 默认 | 适用场景 | 注意事项 |
|---|---|---|---|
| `配置结构` | 是 | 浏览配置文件与上下文层级；定位 `server`/`location`/`proxy_pass`；检查启用/禁用状态、注释、代理摘要；展开 include 与查看搜索命中；获取 `context_pos_path` | 不展示完整 nginx 文本；长值截断后应切换到详情视图查看 |
| `配置详情（Nginx 配置文本）` | 否 | 查看选中上下文的完整 Nginx 配置文本、指令语法、注释与排版；核对或备份精确文本；准备基于现有文本的精确修改说明；查看当前配置文件根文本 | 不承担全局层级导航与整份原生配置文件的递归全量展示（见 [conf-view](conf-view.md)）；文本过长时只展示摘要或片段并提示下钻；不改变写流程的确认与指纹要求 |

静态 Markdown 骨架（客户端不支持交互控件时降级使用）：

```text
视图切换：[配置结构]（当前） | [配置详情（Nginx 配置文本）]

### 配置结构
（fenced text 缩进树，来自 web_server_config_get）

### 配置详情（Nginx 配置文本）
（fenced nginx 代码块，来自 web_server_config_get_context_text_lines）
```

### 数据来源与工具组合

| 视图 | 主数据工具 | 关键参数 | 辅助/组合工具 | 返回与展示 |
|---|---|---|---|---|
| `配置结构` | `web_server_config_get` | `group_id`、`host_id`、`server_name` 必填 | `web_server_config_get_options`（目标三元组）、`web_server_config_get_included`（展开 include）、`web_server_config_search_context_positions`（搜索并标注命中） | `config` 解析树、`original-fingerprints` → fenced `text` 缩进树 |
| `配置详情（Nginx 配置文本）` | `web_server_config_get_context_text_lines` | 目标三元组 + `config` 必填 + `context_pos_path` 必填（空数组 `[]` 表示文件根）+ `original_fingerprints?`（可省略） | `web_server_config_get`（树与节点位置）、`web_server_config_get_included` / `web_server_config_search_context_positions`（提供 include 路径或搜索命中位置） | `lines` → fenced `nginx` 代码块 |

组合流程（按需懒调用，不必预先拉取所有节点文本）：

1. `web_server_config_get_options` 取目标三元组。
2. `web_server_config_get` 取 `config` 与 `original-fingerprints`，默认渲染 `配置结构` 视图。
3. 需要时调用 `web_server_config_get_included` 展开 `paths[]`、`web_server_config_search_context_positions` 定位命中，在结构视图中补充路径或 `[匹配]` 标记。
4. 切换详情视图或选中节点查看详情时，用该位置的 `config` + `context_pos_path` 调用 `web_server_config_get_context_text_lines` 渲染 `nginx` 代码块；查看整份原生配置文本改用 [conf-view](conf-view.md)。
5. 配置变更后（写操作成功或用户要求刷新）重新执行第 2 步并重新获取详情文本。

只读语义边界：上述工具均为既有只读工具（`Group=read`），无副作用、无需 `confirm`，不要求调用方预先持有指纹；上下文读工具的 `original_fingerprints` 可省略，`web_server_config_get` 返回的 `original-fingerprints` 仅供后续写操作。双视图切换是会话展示层约定，不新增 MCP 工具、资源或字段，不引入写参数或 `confirm`。

### 配置结构视图展示规则

配置树字段（含 `main-config`、`configs`）及与 `new_context` 的命名转换见上文“配置树（config）”；以下补充展示相关字段。

`dir_http_proxy_pass`/`dir_stream_proxy_pass` 节点可能携带可选 `proxy-pass` 对象（`original-url`、`protocol`、`addresses[{domain-name, port, sockets, resolve-err}]`、`uri`）；地址列表生成与空值约定见下文说明。

节点展示规则依据前端 `web/src/view/hmdrView/hmdr_conf_struct/index.vue` 的 `toTreeLabel`、`ContextStructBuilder`/`ContextStruct`/`ServerCtx`/`LocationCtx`/`HTTPProxyPassCtx`/`StreamProxyPassCtx` 与 `formatExtendLabel`：`formatExtendLabel` 仅处理 `dir_http_proxy_pass`/`dir_stream_proxy_pass`，遍历 `proxy-pass.addresses` 把每项拼成 `domain-name:port` 并以 `, ` 连接，无有效地址时返回空串；`<== ...反向代理至：` 与 `(已禁用的上下文)` 前缀由 `HTTPProxyPassCtx`/`StreamProxyPassCtx`/`ContextStruct` 生成。

| `context-type` | 启用时展示 | 禁用时展示 | 附加摘要 `extendLabel` |
|---|---|---|---|
| `directive` | `<value>;` | `<value>;  [已禁用]` | 无 |
| `dir_http_proxy_pass` | `proxy_pass <value>;` | `proxy_pass <value>;  [已禁用]` | 含 `proxy-pass.addresses` 时：`<== HTTP(s)反向代理至：<domain:port, ...>` |
| `dir_stream_proxy_pass` | `proxy_pass <value>;` | `# proxy_pass <value>;` | 含 `proxy-pass.addresses` 时：`<== TCP/UDP反向代理至：<domain:port, ...>` |
| `comment` | `# <value>` | 无启用概念 | 无 |
| `inline_comment` | `└─ # <value>` | 无启用概念 | 无 |
| `server` | `server` | `server  [已禁用]` | 从启用的直接子节点汇总：`<== 侦听端口：“...”`（无 `listen` 时为 `<== 侦听默认端口：“80/8000”？`），有 `server_name` 时追加 `，服务名：“...”`，有 `dir_stream_proxy_pass` 时追加 `，代理至：“<value> (<domain:port, ...>)”`（取最后一个启用的直接子节点） |
| `location` | `location: <value>` | `location: <value>  [已禁用]` | 按 `params` 顺序取首个启用的直接 `root` 指令或 `dir_http_proxy_pass` 子节点：`root` 显示 `<== 静态资源路径：“<rootPath>”`；`dir_http_proxy_pass` 显示 `<== 代理至：“<value> (<domain:port, ...>)”`；都无则显示 `<== 默认静态资源路径：“html”？` |
| 其余容器/上下文（`http`、`events`、`stream`、`upstream`、`include`、`types`、`if`、`config` 等） | 有值：`<type>: <value>`；无值：`<type>` | 行尾 `[已禁用]` | `include` 见“联动规则” |

说明：

- 文本树约定：各类型的禁用展示与无启用概念类型见上表；行尾 `[已禁用]` 对应前端 `(已禁用的上下文)` 前缀与禁用配色。
- `server`/`location` 的摘要只统计启用的直接子节点；`proxy-pass.addresses` 缺失、为 `null` 或空数组时 `formatExtendLabel` 返回空串，不生成地址列表、不编造解析地址。
- 每个节点一行，缩进对应 `params` 嵌套层级，保持 `params` 顺序。

### 配置详情（Nginx 配置文本）视图展示规则

- 使用 fenced `nginx` 代码块展示 `web_server_config_get_context_text_lines` 返回的 `lines`，保留原文缩进；代码块上方标注 `config` 与 `context_pos_path`。
- 未选中节点时使用当前配置文件根（`context_pos_path` 传 `[]`，语义为文件根）；本视图仅展示选中上下文或当前文件根的文本，不展示整份原生配置文件全量数据。
- 切换视图保持同一目标三元组与选中位置，不改变写流程的确认与指纹要求；长文本截断并注明总行数或截断说明，提示限定上下文/搜索下钻。

模板示意：代码块上方标注 `config` 与 `context_pos_path`：

```text
config: nginx.conf  context_pos_path: [3,2,2]
```

```nginx
location /api {
    proxy_pass http://upstream-api;
}
```

### 树形模板、示例与定位联动

配置文件清单与主配置树模板（占位数据）：

```text
config files:
  - nginx.conf (main-config)
  - conf.d/location.conf

config: nginx.conf  [context_pos_path: []]
  [0] user nginx;
  [1] worker_processes 1;
  [2] events
    [2,0] worker_connections 1024;
  [3] http
    [3,0] include: mime.types
      paths: mime.types
    [3,1] sendfile on;  [已禁用]
    [3,2] server  <== 侦听端口：“80”，服务名：“web-a”
      [3,2,0] listen 80;
      [3,2,1] server_name web-a;
      [3,2,2] location: /api  <== 代理至：“http://upstream-api (upstream-api:80)”
        [3,2,2,0] proxy_pass http://upstream-api;  <== HTTP(s)反向代理至：upstream-api:80
      [3,2,3] location: /static  <== 静态资源路径：“html”
        [3,2,3,0] root html;
    [3,3] # 注释内容
```

联动规则：

- 行首 `[context_pos_path]` 为节点在 `params` 中的索引路径，直接对应工具入参的 `config` + `context_pos_path`；纯浏览展示可省略行首索引，但须说明其用途，调用工具时 `context_pos_path` 字段仍必填（根节点传 `[]`）。
- `include` 节点下附 `web_server_config_get_included` 返回的 `paths[]`，并说明可按该路径切换 `config` 查询。
- 搜索命中时在对应节点行尾标 `[匹配]`，搜索响应的 `positions[]` 每项为 `{config, context_pos_path}`。
- 长值截断显示 `...（共 N 字符）`；大配置先展示文件清单 + 顶层骨架，再按请求展开子树；原始 JSON 仅在调试或用户明确要求时输出。

搜索命中表格模板（占位数据）：

| # | config | context_pos_path | 命中节点/摘要 |
|---|---|---|---|
| 1 | nginx.conf | `[3,2,2,0]` | `proxy_pass http://upstream-api;` |

## 输入输出

### 配置只读工具（配置结构展示只读模式，配置编辑读写模式复用）

| 工具 | 入参 | 出参 |
|---|---|---|
| `web_server_config_get` | 目标三元组（`group_id`、`host_id`、`server_name` 必填） | `{"config": <bifrost 解析树 JSON>, "original-fingerprints": {"<文件>": "<指纹>"}}`；`config` 为空配置时服务端返回后端错误（`140401`） |
| `web_server_config_get_context_text_lines` | 目标三元组 + `config`（必填）+ `context_pos_path`（必填，空数组 `[]` 表示文件根）+ `original_fingerprints`（可选，省略时读取当前配置） | `{"lines": "<该上下文的文本>"}` |
| `web_server_config_get_included` | 目标三元组 + `config`（必填）+ `context_pos_path`（必填，必须指向 `include` 上下文；传空数组会解析到文件根并因类型不是 include 而失败）+ `original_fingerprints`（可选） | `{"paths": ["<include 引入的配置文件路径>", ...]}` |
| `web_server_config_search_context_positions` | 目标三元组 + `keywords`（必填，非空字符串）+ `is_regexp_rule`（可选，`keywords` 是否为正则）+ `is_only_in_current`（可选，是否仅在当前配置文件内搜索、不沿 include 进入被引入的配置文件）+ `starting_position_list`（必填且非空，`[{config, context_pos_path}]`，列表元素中的 `config` 与 `context_pos_path` 均必填，缺失字段会被 schema 拒绝、空列表由服务端以 `140201` 拒绝；搜索从各起始位置的子节点向下级联，传 `{config: "<文件名>", context_pos_path: []}` 的文件根位置可搜索整份配置文件）+ `original_fingerprints`（可选） | `{"positions": [{"config": "<文件>", "context_pos_path": [<索引路径>]}, ...]}` |

以上 4 个工具均为既有只读工具（`Group=read`），只读语义与 `original_fingerprints` 规则见上文“只读语义边界”。

### 通用写请求字段

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `group_id` | integer | 是 | 分组 id，非 0，来自 `web_server_config_get_options` |
| `host_id` | integer | 是 | 主机 id，非 0 |
| `server_name` | string | 是 | 目标 Web 服务器 server 名，非空 |
| `position` | object | 是（`update_config` 除外） | `{config（必填，非空）, context_pos_path（必填；写工具要求非空路径，空数组 [] 仅 web_server_config_change_enabled_state 可用，表示文件根）}` |
| `original_fingerprints` | object(string→string) | 是 | `web_server_config_get` 返回的指纹映射 |
| `confirm` | boolean | 运行时必须 `true` | `methods.require-confirm=true` 时缺省或 false 返回 `140202` |

### 写工具专属字段

| 工具 | 专属字段 | 响应 |
|---|---|---|
| `web_server_config_change_enabled_state` | `position`、`enabled`（boolean，必填） | `WriteResponse`（operation `change-enabled-state`） |
| `web_server_config_modify_context_value` | `position`、`new_context`（必填）、`disable_the_target`（可选） | `WriteResponse`（operation `modify-context-value`） |
| `web_server_config_remove` | `position` | `WriteResponse`（operation `remove`） |
| `web_server_config_move` | `position`（目标位置）、`moved_context`（源位置） | `WriteResponse`（operation `move`） |
| `web_server_config_insert_with_clone` | `position`（目标位置）、`clone_context`（源位置）、`disable_the_target`（可选） | `WriteResponse`（operation `insert-with-clone`） |
| `web_server_config_modify_with_clone` | `position`、`clone_context`、`disable_the_target`（可选） | `WriteResponse`（operation `modify-with-clone`） |
| `web_server_config_insert_with_new` | `position`、`new_context`、`disable_the_target`（可选） | `WriteResponse`（operation `insert-with-new`） |
| `web_server_config_modify_with_new` | `position`、`new_context`、`disable_the_target`（可选） | `WriteResponse`（operation `modify-with-new`） |
| `web_server_config_update_config` | `data`（整份配置树的 JSON 字符串，必填；结构与 `web_server_config_get` 返回的 `config` 一致）、`original_fingerprints`（必填） | `WriteResponse`（operation `update-config`） |
| `web_server_bin_cmd_exec` | `args`（string[]，必填非空）、`confirm` | `{"successful": bool, "stdout": string, "stderr": string}` |

### new_context（递归结构）

`web_server_config_insert_with_new`、`web_server_config_modify_context_value`、`web_server_config_modify_with_new` 的输入 schema 使用手写 `$defs.new_context`：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `enabled` | boolean | 否 | 省略即 false；启用节点必须显式 `true` |
| `context_type` | string | 是 | nginx 上下文类型，如 `location`、`upstream`、`directive`、`server`、`http` 等 |
| `context_value` | string | 否 | 上下文值，如 location 路径或 directive 指令文本 |
| `children` | new_context[] | 否 | 子节点，按配置中的顺序排列 |

## 位置与拖拽语义

前端 `hmdr_conf_struct` 的 `handleTreeNodeDrop` 将拖放点换算为写入位置：

| 拖放方式 | 目标 `position` 换算 | 说明 |
|---|---|---|
| `before`（放到目标节点之前） | 目标节点位置不变 | 插入到该节点所在父级的该索引处 |
| `after`（放到目标节点之后） | 目标位置 `context_pos_path` 末位 + 1 | 插入到该节点之后 |
| `inner`（拖入目标节点内部） | 目标位置 `context_pos_path` 追加 `children.length` | 作为目标节点最后一个子节点 |

- 拖拽模式：`mv`（移动）→ `web_server_config_move`，源上下文放 `moved_context`；`cp`（复制）→ `web_server_config_insert_with_clone`，源上下文放 `clone_context`。
- `disable_the_target` 对应前端“禁用拖放点上下文”勾选：对 `insert_with_clone`、`insert_with_new`、`modify_context_value`、`modify_with_clone`、`modify_with_new` 生效；**`web_server_config_move` 没有该字段**（前端 HTTP move 会带 `disable-the-target`，MCP schema 为 closed object，不得传入）。
- 拖拽限制（与前端一致）：
  - 叶子类型（`directive`、`inline_comment`、`comment`、`dir_http_proxy_pass`、`dir_stream_proxy_pass`）不能接收 `inner` 拖放（只能 `before`/`after`）。
  - `include` 下的叶子节点不可被拖动（前端 `allowTreeDrag` 排除）。
  - 拖放目标是叶子或无效节点时，前端不允许放置，编排时不要对该类位置发起写请求。
- 写入后的配置树顺序即 `children` 数组顺序；一次只提交一个节点变更。

## creator → new_context 构造规则

前端 creator 生成的是 kebab-case 的 HTTP 请求体（`context-type`、`context-value`、`children-context-meta`）；MCP 需按“配置树（config）”的字段转换规则改为 `new_context` 的 snake_case，并按“启用/禁用语义”**必须显式 `enabled: true`**（前端 creator 自带该值，MCP 默认为 false）。

| creator | context_type | context_value | children 规则 |
|---|---|---|---|
| `comment` | `comment` | 注释文本 | 无（注入注释时前端未显式加 `#`，按后端解析器约定保留原文本；MCP 编排建议仅填注释文本内容） |
| `comment`（同行注释） | `inline_comment` | 注释文本 | 无；语义为“前一非注释上下文末尾同行注释” |
| `directive` | `directive` | 指令键 + 空格 + 参数值（无参数值时为指令键） | 可无 |
| `dirHTTPProxyPass` | `dir_http_proxy_pass` | 被代理 URL（如 `http://upstream-api`） | 无 |
| `dirStreamProxyPass` | `dir_stream_proxy_pass` | 被代理地址（如 `<backend-host>:3306`） | 无 |
| `events` | `events` | `""` | 容器子节点 |
| `http` | `http` | `""` | 容器子节点 |
| `stream` | `stream` | `""` | 容器子节点 |
| `if` | `if` | `"(" + 条件 + ")"`（含括号，如 `($request_method = POST)`） | 条件块子节点 |
| `location` | `location` | `match 修饰符 + " " + 路径` 或仅路径（`=`、`~`、`~*`、`^~` 可选，空修饰符时只写路径） | 按类型：`empty` 无子节点；`static` 追加 directive `root <rootPath>`（rootPath 缺省 `html`）；`proxy` 追加 `dir_http_proxy_pass` 子节点（value 为代理 URL） |
| `server` | `server` | 无（省略 `context_value`） | 子节点按顺序：directive `listen <listenPort>`（80–65535）；父级为 `http` 时：SSL 开启追加 `ssl on`、证书 `ssl_certificate <certCrtPath>`、私钥 `ssl_certificate_key <certKeyPath>`，并追加 `server_name <name>`（默认 `localhost`） |
| `upstream` | `upstream` | upstream 名称 | 每个后端一条 directive，value 为 `server <addr>` 或 `server <addr> <params>` |

**注意（前端疑似笔误）**：`locationCreator.vue` 的 proxy 分支使用 `context_type: "http_dir_proxy_pass"`，而实际上下文类型是 `dir_http_proxy_pass`（与 `dirHTTPProxyPassCreator.vue`、前端树展示及后端一致）。MCP 编排**一律生成 `dir_http_proxy_pass`**，不要生成 `http_dir_proxy_pass`。

## 编排步骤

### 公共读取步骤（只读与写流程共用）

1. **发现目标**：`web_server_config_get_options`（或资源 `heimdallr://web-servers`）确定 `group_id` / `host_id` / `server_name`。
2. **读取结构树与指纹**：`web_server_config_get` 取 bifrost 配置结构树 `config` 与 `original-fingerprints`；只读展示可忽略指纹，写流程必须留存最新指纹。
3. **定位与下钻**：按 `params` 层级遍历，或调用 `web_server_config_search_context_positions` 搜索、`web_server_config_get_included` 展开 include、`web_server_config_get_context_text_lines` 查看选中节点文本；按需在 `配置结构` / `配置详情（Nginx 配置文本）` 双视图间切换；写流程据此得到确切 `{config, context_pos_path}`。

### 配置结构只读流程（只读模式）

4. **刷新**：配置变更（他人修改、写操作成功或用户要求刷新）后重新执行第 2 步并重新获取节点文本；仅只读展示时不进入写流程，不传 `confirm`。

### 配置编辑写流程（读写模式）

4. **构造请求**：目标三元组（扁平）+ `position`（及 `moved_context`/`clone_context`/`new_context`/`enabled`/`disable_the_target` 等动作字段）+ `original_fingerprints`；入参全部 snake_case，只使用 schema 已声明字段。
5. **前置校验**：目标非空、`config` 非空、位置类型合法（值编辑不用于容器类型；叶子不接收 `inner`）、`new_context` 启用字段符合规则、指纹为最新、写开关已启用。
6. **向用户确认**：说明将执行的 operation、目标位置与变更内容；取得同意后才传 `confirm: true` 调用；一次一个变更。
7. **结果确认**：检查 `IsError`；成功时核对响应的 `operation` 与 `succeeded`，并保留固定 `message` 语义（需重读确认）。
8. **写后重读（强制）**：按“写后确认与重读（强制）”重新读取、核对并更新指纹；需要配置生效时按“配置重载”向用户确认后执行（需高权限开关）。

## 调用示例

下面的只读示例无需 `confirm` 与指纹；写操作示例均应在向用户说明并取得同意后再发送。示例中的 `group_id`、`host_id` 与 `context_pos_path` 索引均为占位示意。

### 只读示例（配置结构展示/配置编辑复用）

#### 读取配置树与指纹

```json
{
  "name": "web_server_config_get",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a"
  }
}
```

预期返回（摘录）：

```json
{
  "config": {
    "main-config": "nginx.conf",
    "configs": {
      "nginx.conf": {
        "enabled": true,
        "context-type": "config",
        "value": "nginx.conf",
        "params": [
          { "context-type": "directive", "value": "user nginx" },
          {
            "enabled": true,
            "context-type": "http",
            "params": [
              {
                "enabled": true,
                "context-type": "server",
                "params": [
                  { "context-type": "location", "value": "/api", "params": [] }
                ]
              }
            ]
          }
        ]
      }
    }
  },
  "original-fingerprints": {
    "nginx.conf": "<文件指纹>"
  }
}
```

#### 读取上下文文本

```json
{
  "name": "web_server_config_get_context_text_lines",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "config": "nginx.conf",
    "context_pos_path": [8, 12, 0]
  }
}
```

预期返回：`{"lines": "location /api {\n    proxy_pass http://upstream-api;\n}\n"}`。

#### 查看 include 引入的文件

```json
{
  "name": "web_server_config_get_included",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "config": "nginx.conf",
    "context_pos_path": [8]
  }
}
```

预期返回：`{"paths": ["conf.d/location.conf", "conf.d/server_*.conf"]}`。

#### 正则搜索（指定起始位置）

```json
{
  "name": "web_server_config_search_context_positions",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "keywords": "proxy_pass\\s+http://",
    "is_regexp_rule": true,
    "is_only_in_current": false,
    "starting_position_list": [
      { "config": "nginx.conf", "context_pos_path": [8, 12] }
    ]
  }
}
```

预期返回（位置的路径字段为 snake_case）：

```json
{
  "positions": [
    { "config": "nginx.conf", "context_pos_path": [8, 12, 0] }
  ]
}
```

以下写操作示例均需用户确认：

### 启用/禁用上下文

```json
{
  "name": "web_server_config_change_enabled_state",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 12] },
    "enabled": false,
    "original_fingerprints": { "nginx.conf": "<最近一次 get 返回的指纹>" },
    "confirm": true
  }
}
```

预期返回：

```json
{
  "server-name": "web-a",
  "operation": "change-enabled-state",
  "succeeded": true,
  "message": "the configuration change was applied, read the configuration again to confirm it"
}
```

### 编辑节点值

```json
{
  "name": "web_server_config_modify_context_value",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 12, 0] },
    "new_context": {
      "enabled": true,
      "context_type": "dir_http_proxy_pass",
      "context_value": "http://upstream-api-v2"
    },
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `modify-context-value`。

### 新建 location（creator 等价构造）

```json
{
  "name": "web_server_config_insert_with_new",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 12, 3] },
    "new_context": {
      "enabled": true,
      "context_type": "location",
      "context_value": "~ ^/api/(.*)$",
      "children": [
        {
          "enabled": true,
          "context_type": "dir_http_proxy_pass",
          "context_value": "http://upstream-api"
        }
      ]
    },
    "disable_the_target": false,
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `insert-with-new`。

### 拖拽移动（mv）

```json
{
  "name": "web_server_config_move",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 2] },
    "moved_context": { "config": "nginx.conf", "context_pos_path": [8, 12, 0] },
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `move`。

### 拖拽复制（cp）

```json
{
  "name": "web_server_config_insert_with_clone",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 12, 4] },
    "clone_context": { "config": "nginx.conf", "context_pos_path": [8, 12, 0] },
    "disable_the_target": true,
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `insert-with-clone`。

### 删除节点

```json
{
  "name": "web_server_config_remove",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "position": { "config": "nginx.conf", "context_pos_path": [8, 12, 4] },
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `remove`。

### 整份替换（谨慎使用）

```json
{
  "name": "web_server_config_update_config",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "data": "{\"main-config\":\"nginx.conf\",\"configs\":{\"nginx.conf\":{\"enabled\":true,\"context-type\":\"config\",\"value\":\"nginx.conf\",\"params\":[]}}}",
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `update-config`。仅在用户明确要求全量替换且已阅读完整现状、知晓风险时使用；`data` 是整份配置树的 JSON 字符串（字段结构与 `web_server_config_get` 返回的 `config` 一致，后端按 JSON 解析，不是 nginx 文本），会替换解析该服务器时所用的文件集合；应先用 `web_server_config_get` 读取现有结构树作为修改基础，并用 `web_server_config_get_text_lines` 备份当前文本（整份原生文本读取说明见 [conf-view](conf-view.md)）。

### 配置重载

```json
{
  "name": "web_server_bin_cmd_exec",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "args": ["-s", "reload"],
    "confirm": true
  }
}
```

预期返回（成功示意）：

```json
{
  "successful": true,
  "stdout": "nginx: configuration file /etc/nginx/nginx.conf test is successful",
  "stderr": ""
}
```

说明：
- 前端 `webServerReloadButton.vue` 实际发送 `args: ["-s", "reload"]`；但工具的 schema 描述称 `args` 首元素为要运行的可执行文件。若调用失败，读取错误帧与 `stderr`/`stdout` 核对，并参照 `tools_contract.json` 中该工具的字段说明；不要反复重试或擅自换命令。
- 重载属于高权限能力：需要同时满足 `methods.write-enabled=true` 与 `methods.high-privileged-enabled=true`；未启用时降级为提示用户使用页面重载或联系管理员，不绕过开关。
- 失败时前端展示 `stderr`，成功时展示 `stdout`；编排把 `successful` 与输出一并如实报告。

## 写后确认与重读（强制）

- 写工具成功并不等于页面已刷新：必须重新调用 `web_server_config_get` 取新的 `config` 树与 `original-fingerprints`，在树中验证目标节点的新状态（存在性、顺序、值、`enabled`）。
- 后续任何写操作必须使用这份新指纹；若继续使用旧指纹，后端会以指纹冲突拒绝。
- 重读核对后，若用户需要配置生效，再向用户确认并执行重载（`web_server_bin_cmd_exec`）。
- 写操作成功后服务端的统计连通性缓存会自动失效：后续 `web_server_statistics_get_proxy_service_info` / `connectivity_check` 会重新探测，不需手动刷新。

## 失败回退与降级

- **只读失败（`IsError`）**：读取 `_meta["error-code"]`、`error-namespace` 与 content 中的原因链定位问题。
- **只读入参错误（`140201`）**：目标三元组错误按 SKILL.md“目标三元组”修正；`the configuration file name must not be empty, use the read tools to list the configuration tree first` → 先 `web_server_config_get` 取文件与配置树；`the search keywords must not be empty` → 补非空关键字后重试；`the starting position list must not be empty, read the configuration tree first` → 至少传入一个起始位置（搜索整份配置文件时传文件根位置 `{config, context_pos_path: []}`）后重试。
- **配置变化/指纹失效/冲突**：重新 `web_server_config_get` 取最新配置树与 `original-fingerprints`，基于新树重新定位；写操作需向用户说明“配置已变化”并重新征求确认；上下文读工具可省略指纹，显式传入时须使用最新指纹。
- **目标不存在**：重新 `web_server_config_get_options`（或读取 `heimdallr://web-servers`）刷新目标。
- **读工具不在 `tools/list`**：说明当前部署未开启读能力（`methods.read-enabled=false`）或被白名单裁剪，不重复调用。
- **未确认（`140202`）**：不要在未征得用户同意前直接补 `confirm: true`；先向用户说明变更内容并取得确认，再携带 `confirm: true` 重新调用。
- **位置非法/目标不存在（`140201`）**：重新读取配置树定位新的 `context_pos_path`；若节点已被他人删除，向用户报告并停止。
- **schema 拒绝**：若缺少必填字段（`group_id`、`host_id`、`server_name`、`keywords`、`starting_position_list`、`config`、`context_pos_path` 等）或传了未声明字段（如给 `new_context` 传 kebab-case 字段名），会被协议/schema 校验以 `InvalidParams`（`-32602`）拒绝；对照本文件与 `tools_contract.json` 修正后重试。
- **写入开关未启用（工具不在 `tools/list`）**：说明当前部署未开放写能力，不得反复调用或伪造写入结果；提示管理员配置 `methods.write-enabled`。
- **重载高权限未启用/重载失败**：高权限未启用时按“配置重载”说明降级；若命令执行返回 `successful: false`，把 `stderr` 原文报告给用户，不修改配置掩盖失败。
- **`retryable=true` 的错误**：按 SKILL.md“错误帧”的重试规则处理；仍失败则报告错误帧内容（`error-code`、`error-reference`、原因链）。
- **权限/凭据错误**：`140104` 提示联系管理员授权；其余认证类错误（`140101`–`140105`）按 SKILL.md“认证（登录与凭据）”与“错误帧”引导授权页登录后重试，不索要或代填凭据。

## 字段差异提示

前端 HTTP 接口与 MCP 工具的入参命名不同；MCP 入参一律使用 snake_case：

| 场景 | 前端 HTTP / 响应字段 | MCP 入参 / 响应字段 |
|---|---|---|
| server 名 | `srv_name` | `server_name` |
| 位置路径（请求） | `context-pos-path` | `context_pos_path` |
| 位置路径（搜索响应） | `[{config, context-pos-path}]` | `positions[{config, context_pos_path}]` |
| 搜索起始位置 | `starting-position-list` | `starting_position_list` |
| 搜索开关 | `is-regexp-rule`、`is-only-in-current` | `is_regexp_rule`、`is_only_in_current` |
| 指纹（请求） | `original-fingerprints`（kebab） | `original_fingerprints`（snake，读上下文工具可选） |
| 指纹（`web_server_config_get` 响应） | `original-fingerprints` | `original-fingerprints`（响应保持 kebab-case；写请求时改名为 `original_fingerprints` 回传） |
| 目标承载方式（写接口） | `web-server-options` 子对象 | 顶层扁平 `group_id` / `host_id` / `server_name` |

## 注意事项

- **保留原注释与禁用节点**：修改或删除前注意目标位置是否携带注释或处于禁用状态；不要误删相邻注释节点。
- **一次一写**：每完成一次写就重读、核对、更新指纹，避免连续写导致指纹过期与定位漂移。
- **谨慎整份替换**：`web_server_config_update_config` 的 `data` 需传配置树 JSON（不是 nginx 文本），会覆盖整份配置，前端页面未封装该能力；仅在用户明确要求且已说明风险时使用。
- **include 目标谨慎**：修改 include 引入文件中的节点前，先用 `web_server_config_get_included` 查看 `paths[]`，并结合搜索响应的 `positions[].config` 与当前配置树确认文件归属，据实指定 `config`，避免改错配置文件。
- **配置写入不会自动生效**：需要 reload 才生效；写入成功但未重载前，运行中的 nginx 仍按旧配置工作。
