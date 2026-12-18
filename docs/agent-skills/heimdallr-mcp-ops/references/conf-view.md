# 配置只读查看（conf-view）

## 功能说明

对应前端 `hmdr_conf` 页面（`web/src/view/hmdrView/hmdr_conf/index.vue`）以及 `hmdr_conf_struct` 的只读能力：选择目标 Web 服务器，查看 nginx 配置原文、解析树、上下文文本、include 引入的配置文件，以及按关键字搜索上下文位置。本节全部是读工具（`Group=read`，默认启用），无副作用，无需 `confirm`，也不要求预先持有指纹。

## 页面操作与 MCP 编排映射

| 页面操作 | 前端 HTTP 接口 | MCP 工具 |
|---|---|---|
| 目标选择（分组→主机→Web 服务器级联选择器） | `GET /conf/getOptions` | `web_server_config_get_options`（或资源 `heimdallr://web-servers`） |
| `hmdr_conf` 查询并展示原始配置文本 | `POST /conf/getConfInfo` | `web_server_config_get_text_lines` |
| `hmdr_conf_struct` 加载配置树与指纹 | `POST /conf/get-conf-struct` | `web_server_config_get` |
| 查看某个上下文节点的文本 | `POST /conf/get-context-text` | `web_server_config_get_context_text_lines` |
| 展开 include 引入的配置文件路径 | `POST /conf/get-includes` | `web_server_config_get_included` |
| 搜索配置上下文位置 | `POST /conf/search-ctx-poses` | `web_server_config_search_context_positions` |

## 关键概念

- **目标三元组**：`group_id`（整数，可省略）、`host_id`（整数，可省略）、`server_name`（字符串，必填）。来自 `web_server_config_get_options` 的 `options` 树。
- **位置对象**：`{"config": "<配置文件名>", "context_pos_path": [<索引路径>]}`。`config` 必填；`context_pos_path` 为空数组（或省略）表示文件/上下文根。
- **解析树**：`web_server_config_get` 的 `config` 是后端解析出的整份配置 JSON，形如 `{"main-config": "<主配置文件>", "configs": {"<文件>": {"enabled": ..., "context-type": "config", "value": "<文件>", "params": [...]}}}`；节点常见字段为 `enabled`、`context-type`、`value`、`params`（子节点）。
- **指纹**：`web_server_config_get` 响应里的 `original-fingerprints`（`map[string]string`）。后续要进行写操作时，必须把这份映射作为写请求的 `original_fingerprints` 回传；读上下文工具可省略 `original_fingerprints`，服务端会自动读取当前指纹补齐。

## 输入输出

### web_server_config_get_options

- 入参：无（`{}`）。
- 出参：`{"options": GroupMetaView[]}`。
  - `GroupMetaView`：`label`（显示名）、`value`（分组 id，整数）、`children: HostMetaView[]`。
  - `HostMetaView`：`label`（显示名）、`value`（主机 id，整数）、`children: WebServerMetaView[]`。
  - `WebServerMetaView`：`label`（显示名）、`value`（字符串，传给其他工具的 `server_name`）。

### web_server_config_get_text_lines

- 入参：目标三元组（`group_id`、`host_id`、`server_name`）。
- 出参：`{"lines": "<整份配置文本，每行一条语句>"}`。

### web_server_config_get

- 入参：目标三元组。
- 出参：`{"config": <解析树 JSON>, "original-fingerprints": {"<文件>": "<指纹>"}}`。
- 说明：`config` 为空配置时服务端返回后端错误（`140401`）。

### web_server_config_get_context_text_lines

- 入参：目标三元组 + `config`（必填）+ `context_pos_path`（可选，空数组表示文件本身）+ `original_fingerprints`（可选，省略时读取当前配置）。
- 出参：`{"lines": "<该上下文的文本>"}`。

### web_server_config_get_included

- 入参：目标三元组 + `config`（必填）+ `context_pos_path`（可选）+ `original_fingerprints`（可选）。
- 出参：`{"paths": ["<include 引入的配置文件路径>", ...]}`。

### web_server_config_search_context_positions

- 入参：目标三元组 + `keywords`（必填，非空字符串）+ `is_regexp_rule`（可选，`keywords` 是否为正则）+ `is_only_in_current`（可选，是否只搜索起始位置本身而不搜索其子节点）+ `starting_position_list`（可选，`[{config, context_pos_path}]`，为空时搜索整份配置）+ `original_fingerprints`（可选）。
- 出参：`{"positions": [{"config": "<文件>", "context_pos_path": [<索引路径>]}, ...]}`。

## 编排步骤

1. 调用 `web_server_config_get_options`（或读取资源 `heimdallr://web-servers`），从 `options` 树取出目标三元组。
2. 查看原文：`web_server_config_get_text_lines`；查看结构与指纹：`web_server_config_get`（保存 `original-fingerprints` 供后续写操作）。
3. 定位目标上下文：在 `config` 树中按 `params` 层级遍历，或调用 `web_server_config_search_context_positions` 搜索，或调用 `web_server_config_get_included` 查看 include 路径。
4. 读取目标上下文文本：`web_server_config_get_context_text_lines`（传 `config` + `context_pos_path`；后续不写时可省略指纹）。
5. 若下一步要修改配置：必须回到 `web_server_config_get` 取最新 `original-fingerprints`，并把它填入写请求的 `original_fingerprints`；写后需重新 `get` 刷新。

## 调用示例

### 目标选择

```json
{
  "name": "web_server_config_get_options",
  "arguments": {}
}
```

预期返回（摘录）：

```json
{
  "options": [
    {
      "label": "group-a",
      "value": 1,
      "children": [
        {
          "label": "host-a",
          "value": 2,
          "children": [
            { "label": "web-a", "value": "web-a" }
          ]
        }
      ]
    }
  ]
}
```

### 读取原始配置文本

```json
{
  "name": "web_server_config_get_text_lines",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a"
  }
}
```

预期返回：`{"lines": "user nginx;\nworker_processes 1;\n..."}`。

### 读取配置树与指纹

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

### 读取上下文文本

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

### 查看 include 引入的文件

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

### 正则搜索（指定起始位置）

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

## 结果确认与失败回退

- 读工具失败时返回 `IsError: true` 错误帧：读取 `_meta["error-code"]`、`error-namespace` 与 content 中的原因链定位问题。
- `140201`（入参非法）常见原因：
  - `the web server name must not be empty`：`server_name` 为空 → 重新 `get_options` 取值。
  - `the configuration file name must not be empty, use the read tools to list the configuration tree first`：`config` 为空 → 先 `web_server_config_get` 列出文件与配置树。
  - `the search keywords must not be empty`：`keywords` 为空字符串 → 补非空关键字后重试。
- 目标不存在或三元组已变化：重新调用 `web_server_config_get_options`（或读取 `heimdallr://web-servers`）刷新目标。
- 指纹失效或后端判定配置已变化：重新 `web_server_config_get` 取最新配置树与 `original-fingerprints`，基于新树重新定位。
- 凭据类错误：`140101` 未登录 → 引导用户通过授权页登录（海姆达尔账号或个人 API Key）后重试；`140102`/`140103` → 登录凭据失效或过期，引导用户通过授权页重新登录后重试，不要重复使用同一失效凭据；`140104` 无权限 → 告知用户联系管理员授权；`140105`（不支持 `-32042` URL elicitation 的客户端降级路径）→ 把错误信息中的授权页链接展示给用户，浏览器登录（海姆达尔账号或个人 API Key）完成后以同一会话重试原调用（不索要密码、验证码、API Key 或 API Secret）。
- `retryable=true`（如 `140402` 503）：按 `retry-after`（无该字段则退避）最多重试一次；仍失败则如实报告。
- 读工具被裁剪不在 `tools/list`：说明当前部署未开放该能力，不重复调用。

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

- 读上下文工具虽然可省略 `original_fingerprints`，但 `config` 不可省略；先用 `web_server_config_get` 确定文件与路径索引。
- `config` 解析树中的节点字段为 kebab-case（`context-type`、`value`、`params`），与写请求 `new_context` 的 snake_case（`context_type`、`context_value`、`children`）不同，构造写请求时需要转换，不能把树节点原样当 `new_context` 提交。
- 整份配置文本可能很长，注意上下文占用：优先用搜索定位路径再按需读取上下文文本。
- 搜索的正则模式（`is_regexp_rule: true`）下 `keywords` 按正则解释，其他情况按普通文本匹配；`starting_position_list` 为空表示搜索整份配置。
- 只读查看即可回答用户问题时，不要进入写流程，也不要传 `confirm`。
