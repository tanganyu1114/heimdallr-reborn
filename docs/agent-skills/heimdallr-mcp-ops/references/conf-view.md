# 配置文件展示（conf-view）

## 功能说明

对应前端“配置文件展示”页面（`web/src/view/hmdrView/hmdr_conf/index.vue`）：选择目标 Web 服务器后，对配置文件进行递归、只读、全量的展示；展示的是 nginx 官方原生的序列化配置文件数据，并非 bifrost 反序列化的配置结构树。

本页对应 2 个只读工具（`Group=read`，默认启用，无副作用，无需 `confirm`，也不要求预先持有指纹）：

- `web_server_config_get_options`：目标选择（与配置结构展示/配置编辑页面共用），对应 `GET /conf/getOptions`。
- `web_server_config_get_text_lines`：读取整份 nginx 原生配置文本，对应 `POST /conf/getConfInfo`。

说明：结构化配置树、搜索、include 展开、单节点上下文文本与配置编辑属于“配置结构展示”（只读模式）与“配置编辑”（读写模式）页面（`conf-struct`），见 [conf-struct](conf-struct.md)。`conf-view` 不是 `配置结构` 视图，也不使用“配置上下文双视图切换”。

## 页面操作与 MCP 编排映射

| 前端操作 | 前端 HTTP 接口 | MCP 工具 |
|---|---|---|
| 目标选择（分组→主机→Web 服务器级联选择器） | `GET /conf/getOptions` | `web_server_config_get_options`（或资源 `heimdallr://web-servers`） |
| 查询并递归、只读、全量展示 nginx 原生配置文本 | `POST /conf/getConfInfo` | `web_server_config_get_text_lines` |

## 关键概念

- **目标三元组**：`group_id`（整数，必填）、`host_id`（整数，必填）、`server_name`（字符串，必填）。来自 `web_server_config_get_options` 的 `options` 树。
- **整份原生配置文本**：`web_server_config_get_text_lines` 返回的 `lines` 即 nginx 官方原生序列化配置文件数据，按 fenced `nginx` 全量只读展示；需要结构化树、搜索、include、节点文本或编辑时，改用 [conf-struct](conf-struct.md)。

## 可视化展示

对应前端“配置文件展示”页面：对 `lines` 使用 fenced `nginx` 代码块全量只读展示，保留原文缩进、注释与顺序；过长时按大结果约束截断并注明总行数或截断说明。

### 工具与展示形式映射

| 工具 | 推荐展示形式 | 说明 |
|---|---|---|
| `web_server_config_get_options` | 3 层嵌套 Markdown 列表 | 目标选择；展示 `label` 与可传值 `group_id`、`host_id`、`server_name` |
| `web_server_config_get_text_lines` | fenced `nginx` 代码块 | 整份原生配置文本全量只读展示；过长截断规则见上文“可视化展示” |

### 展示片段（占位数据）

目标选择（3 层嵌套列表）：

- group-a（`group_id: 1`）
  - host-a（`host_id: 2`）
    - web-a（`server_name: web-a`）

整份原生配置文本（fenced `nginx`，内容为占位示意）：

```nginx
user nginx;
worker_processes 1;
http {
    server {
        listen 80;
        server_name web-a;
        location /api {
            proxy_pass http://upstream-api;
        }
    }
}
```

## 输入输出

### web_server_config_get_options

- 入参：无（`{}`）。
- 出参：`{"options": GroupMetaView[]}`。
  - `GroupMetaView`：`label`（显示名）、`value`（分组 id，整数）、`children: HostMetaView[]`。
  - `HostMetaView`：`label`（显示名）、`value`（主机 id，整数）、`children: WebServerMetaView[]`。
  - `WebServerMetaView`：`label`（显示名）、`value`（字符串，传给其他工具的 `server_name`）。

### web_server_config_get_text_lines

- 入参：目标三元组（`group_id`、`host_id`、`server_name`）。
- 出参：`{"lines": "<整份 nginx 原生配置文本>"}`。
- 说明：后端读取或解析失败时返回 `IsError` 错误帧（如 `140401`）。

## 编排步骤

1. 调用 `web_server_config_get_options`（或读取资源 `heimdallr://web-servers`），从 `options` 树取出目标三元组。
2. 调用 `web_server_config_get_text_lines` 读取整份 nginx 原生配置文本。
3. 按“可视化展示”规则用 fenced `nginx` 代码块展示。
4. 若需要配置结构树、搜索、include 展开、节点文本或写操作，转交 [conf-struct](conf-struct.md)；本页只读，不进入写流程、不传 `confirm`。

## 调用示例

以下示例中的 `group_id`、`host_id` 均为占位示意。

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

### 读取整份配置文本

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

## 结果确认与失败回退

- 读工具失败时返回 `IsError: true` 错误帧：读取 `_meta["error-code"]`、`error-namespace` 与 content 中的原因链定位问题。
- `140201`（入参非法）：目标三元组错误按 SKILL.md“目标三元组”修正并重新 `get_options` 取值。
- 目标不存在或三元组已变化：重新调用 `web_server_config_get_options`（或读取 `heimdallr://web-servers`）刷新目标。
- 后端错误或不可用（如 `140401` / `140402`）：如实报告错误帧，不编造配置文本；重试规则见 SKILL.md“错误帧”。
- 凭据/权限类错误（`140101`–`140105`）：按 SKILL.md“认证（登录与凭据）”与“错误帧”引导授权页登录或联系管理员授权；不索要或代填凭据。
- 读工具被裁剪不在 `tools/list`：说明当前部署未开放该能力，不重复调用。

## 字段差异提示

前端 HTTP 接口与 MCP 工具的入参命名不同；MCP 入参一律使用 snake_case：

| 场景 | 前端 HTTP / 响应字段 | MCP 入参 / 响应字段 |
|---|---|---|
| server 名 | `srv_name` | `server_name` |

上下文位置、搜索、指纹与写请求的字段差异见 [conf-struct](conf-struct.md)“字段差异提示”。

## 注意事项

- **大文本占用**：整份配置文本可能很长，注意上下文占用与输出限制；截断展示并提示下钻，若需定位具体上下文或节点，改用 [conf-struct](conf-struct.md) 的结构化读工具。
- **只读优先**：只读查看即可回答用户问题时，不要进入写流程，也不要传 `confirm`。
