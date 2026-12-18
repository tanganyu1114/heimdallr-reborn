# 配置结构与编辑（conf-struct）

## 功能说明

对应前端 `hmdr_conf_struct`（`index.vue` 只读浏览、`edit_page.vue` 可编辑）及 `webServerReloadButton.vue`：以树形结构浏览目标 Web 服务器的 nginx 配置、搜索上下文、展开 include、查看节点文本，并对配置执行启用/禁用、编辑值、删除、拖拽移动/克隆、通过 creator 新建或覆盖、整份替换与配置重载。

本页覆盖 9 个配置写工具（`Group=write`，需 `methods.write-enabled=true`）和 1 个高权限命令工具（`web_server_bin_cmd_exec`，另需 `methods.high-privileged-enabled=true`）。所有写工具默认受 `methods.require-confirm=true` 约束；只读能力见 [conf-view](conf-view.md)。

## 页面操作与 MCP 编排映射

| 前端操作 | MCP 工具 | 类型 | 关键入参 | operation / 结果 |
|---|---|---|---|---|
| 查看配置树（加载 `get-conf-struct`） | `web_server_config_get` | 读 | 目标三元组 | 返回 `config` 树与 `original-fingerprints` |
| 搜索上下文 | `web_server_config_search_context_positions` | 读 | `keywords` 等 | 返回 `positions[{config, context_pos_path}]` |
| 展开 include | `web_server_config_get_included` | 读 | `config` + `context_pos_path` | 返回 `paths[]` |
| 查看节点文本 | `web_server_config_get_context_text_lines` | 读 | `config` + `context_pos_path` | 返回 `lines` |
| 启用/禁用开关 | `web_server_config_change_enabled_state` | 写 | `position` + `enabled` | `change-enabled-state` |
| 编辑节点值 | `web_server_config_modify_context_value` | 写 | `position` + `new_context`（可选 `disable_the_target`） | `modify-context-value` |
| 删除节点 | `web_server_config_remove` | 写 | `position` | `remove` |
| 拖拽移动（mv） | `web_server_config_move` | 写 | 目标 `position` + 源 `moved_context` | `move` |
| 拖拽复制（cp） | `web_server_config_insert_with_clone` | 写 | 目标 `position` + 源 `clone_context`（可选 `disable_the_target`） | `insert-with-clone` |
| 覆盖为另一个上下文的副本 | `web_server_config_modify_with_clone` | 写 | `position` + `clone_context`（可选 `disable_the_target`） | `modify-with-clone` |
| 从 creator 拖入新建 | `web_server_config_insert_with_new` | 写 | `position` + `new_context`（可选 `disable_the_target`） | `insert-with-new` |
| 用 creator 覆盖已有节点 | `web_server_config_modify_with_new` | 写 | `position` + `new_context`（可选 `disable_the_target`） | `modify-with-new` |
| 整份替换（前端未封装） | `web_server_config_update_config` | 写 | `data` + `original_fingerprints` | `update-config` |
| 配置重载按钮 | `web_server_bin_cmd_exec` | 高权限写 | `args: ["-s", "reload"]` | 返回 `{successful, stdout, stderr}` |

说明：除 `web_server_bin_cmd_exec` 外，以上写工具均需在顶层携带目标三元组（`group_id`、`host_id`、`server_name`）、`original_fingerprints` 与 `confirm: true`。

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

- `position` = `{"config": "<配置文件名>", "context_pos_path": [<索引路径>]}`。
- `context_pos_path` 是节点在每层 `params` 中的下标序列；空数组（或省略）表示文件/上下文根。
- 例：`params[8].params[12].params[0]` 对应 `context_pos_path: [8, 12, 0]`。
- `config` 在位置对象中必填；为空会被服务端拒绝（`140201`，提示先读取配置树）。

### 可编辑值类型（isCtxWithValue）

前端 `hmdr_conf_struct` 只允许编辑值类型节点的值，排除容器类上下文：`events`、`http`、`include`、`server`、`stream`、`types`。编排时对节点执行 `web_server_config_modify_context_value` 前，先确认其 `context-type` 不在该排除列表内（`location`、`if`、`upstream` 等带 `value` 的节点可改；容器节点应改用子操作或覆盖类工具）。

### 指纹（original_fingerprints）

- 来源：`web_server_config_get` 响应的 `original-fingerprints`（`map[string]string`）。
- 写请求字段名为 `original_fingerprints`，必须原样回传最近一次 `web_server_config_get` 的映射；后端据此拒绝覆盖调用方未见过的并发变更。
- 每次写成功后指纹会变化：必须重新 `web_server_config_get` 取新树与新指纹，后续写入一律使用新指纹。
- `web_server_config_update_config` 的 `original_fingerprints` 与 `data` 均为必填，任一为空会被拒绝（`140201`）。

### 确认（confirm）与写响应

- 写工具的 `confirm` 在 schema 中可选，但运行时必须为 `true`；未确认返回 `140202`，原因：`this tool changes the nginx configuration; repeat the call with confirm=true once the change is intended`。
- 成功响应固定结构：`{"server-name": "...", "operation": "<操作名>", "succeeded": true, "message": "the configuration change was applied, read the configuration again to confirm it"}`。
- 所有写工具 schema 均为 closed object（`additionalProperties: false`）：不得传未声明字段（例如 `web_server_config_move` 没有 `disable_the_target` 字段，传入会被 schema 拒绝）。

### 启用/禁用语义（enabled）

- 启用的上下文写入配置文件生效；禁用的上下文保留在配置树中但不生效（前端以灰色/浅色展示）。
- `web_server_config_change_enabled_state` 用顶层 `enabled: true/false` 切换目标节点状态。
- `new_context.enabled` 可省略，但**省略即 false**：新建节点要启用必须显式写 `"enabled": true`；`comment`/`inline_comment` 无启用概念。
- `disable_the_target: true` 表示新插入/覆盖后的上下文以禁用状态写入；它与 `new_context.enabled` 同时存在时，按需只表达一个意图，避免互相矛盾。

## 输入输出

### 通用写请求字段

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `group_id` | integer | 否 | 分组 id（`omitempty`），来自 `web_server_config_get_options` |
| `host_id` | integer | 否 | 主机 id（`omitempty`） |
| `server_name` | string | 是 | 目标 Web 服务器 server 名，非空 |
| `position` | object | 是（`update_config` 除外） | `{config（必填）, context_pos_path（可选）}` |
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
| `web_server_config_update_config` | `data`（整份 nginx 文本，必填）、`original_fingerprints`（必填） | `WriteResponse`（operation `update-config`） |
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

前端 creator 生成的是 kebab-case 的 HTTP 请求体（`context-type`、`context-value`、`children-context-meta`）；MCP 需转换为 `new_context` 的 snake_case（`context_type`、`context_value`、`children`），且**必须显式 `enabled: true`**（前端 creator 自带 `enabled: true`，而 MCP `enabled` 省略即 false）。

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

## 编排步骤（通用写流程）

1. **发现目标**：`web_server_config_get_options`（或资源 `heimdallr://web-servers`）确定 `group_id` / `host_id` / `server_name`。
2. **读取树与指纹**：`web_server_config_get` 取 `config` 解析树与 `original-fingerprints`。
3. **定位目标**：在树中按 `params` 遍历，或 `web_server_config_search_context_positions` 搜索、`web_server_config_get_included` 展开 include、`web_server_config_get_context_text_lines` 查看节点文本；得到确切 `{config, context_pos_path}`。
4. **构造请求**：目标三元组（扁平）+ `position`（及 `moved_context`/`clone_context`/`new_context`/`enabled`/`disable_the_target` 等动作字段）+ `original_fingerprints`；入参全部 snake_case，只使用 schema 已声明字段。
5. **前置校验**：目标非空、`config` 非空、位置类型合法（值编辑不用于容器类型；叶子不接收 `inner`）、`new_context` 已显式 `enabled`、指纹为最新、写开关已启用。
6. **向用户确认**：说明将执行的 operation、目标位置与变更内容；取得同意后才传 `confirm: true` 调用；一次一个变更。
7. **结果确认**：检查 `IsError`；成功时核对响应的 `operation` 与 `succeeded`，并保留固定 `message` 语义（需重读确认）。
8. **写后重读（强制）**：再次 `web_server_config_get` 获取新配置树与新 `original-fingerprints`，核对变更已生效；后续任何写操作使用新指纹。需要让配置生效时，向用户确认后调用 `web_server_bin_cmd_exec` 重载（需高权限开关）。

## 调用示例

所有示例均应在向用户说明并取得同意后再发送。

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

预期返回中 `operation` 为 `move`。注意：move 请求不支持 `disable_the_target`。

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
    "data": "user nginx;\nworker_processes 1;\n...",
    "original_fingerprints": { "nginx.conf": "<指纹>" },
    "confirm": true
  }
}
```

预期返回中 `operation` 为 `update-config`。仅在用户明确要求全量替换且已阅读完整现状、知晓风险时使用；`data` 会替换解析该服务器时所用的文件集合，应先用 `web_server_config_get_text_lines` 备份当前文本。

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

- **未确认（`140202`）**：不要在未征得用户同意前直接补 `confirm: true`；先向用户说明变更内容并取得确认，再携带 `confirm: true` 重新调用。
- **指纹冲突/过期（后端错误）**：重新 `web_server_config_get` 获取最新树与指纹，重新定位目标节点并向用户说明“配置已变化”，重新征求确认后再执行。
- **位置非法/目标不存在（`140201`）**：重新读取配置树定位新的 `context_pos_path`；若节点已被他人删除，向用户报告并停止。
- **schema 拒绝**：若传了未声明字段（如给 move 传 `disable_the_target`、给 `new_context` 传 kebab-case 字段名），会被协议/schema 校验拒绝；对照本文件与 `tools_contract.json` 修正后重试。
- **写入开关未启用（工具不在 `tools/list`）**：说明当前部署未开放写能力，不得反复调用或伪造写入结果；提示管理员配置 `methods.write-enabled`。
- **重载高权限未启用/重载失败**：降级为提示用户在前端页面重载或联系管理员；若命令执行返回 `successful: false`，把 `stderr` 原文报告给用户，不修改配置掩盖失败。
- **`retryable=true` 的错误**：按 `retry-after`（无则退避）最多重试一次；仍失败则报告错误帧内容（`error-code`、`error-reference`、原因链）。
- **权限/凭据错误**：`140104` 提示联系管理员授权；`140101`/`140102`/`140103` 引导用户通过授权页登录（海姆达尔账号或个人 API Key）后重试；`140105`（不支持 `-32042` URL elicitation 的客户端降级路径）把错误信息中的授权页链接展示给用户，浏览器登录（海姆达尔账号或个人 API Key）完成后以同一会话重试原调用（不索要密码、验证码、API Key 或 API Secret）。

## 注意事项

- **保留原注释与禁用节点**：修改或删除前注意目标位置是否携带注释或处于禁用状态；不要误删相邻注释节点。
- **一次一写**：每完成一次写就重读、核对、更新指纹，避免连续写导致指纹过期与定位漂移。
- **谨慎整份替换**：`web_server_config_update_config` 会覆盖整份配置，前端页面未封装该能力；仅在用户明确要求且已说明风险时使用。
- **include 目标谨慎**：修改 include 引入文件中的节点前，先用 `web_server_config_get_included` 确认文件归属，在响应 `positions` 的 `config` 字段中据实指定文件，避免改错配置文件。
- **配置写入不会自动生效**：需要 reload 才生效；写入成功但未重载前，运行中的 nginx 仍按旧配置工作。
- **字段命名**：MCP 入参一律 snake_case；`web_server_config_get` 响应与统计/搜索视图中的 `original-fingerprints`、`context-pos-path` 等 kebab-case 字段只是响应格式，传入工具前需映射为 `original_fingerprints`、`context_pos_path`。
- **`new_context.enabled` 必须显式设置**：省略即 false，会导致新建节点处于禁用状态。
- **不要生成 `http_dir_proxy_pass`**：该类型仅存在于前端 `locationCreator.vue` 的疑似笔误分支，MCP/后端一律使用 `dir_http_proxy_pass`。
