# 代理统计与连通性检查（statistics）

## 功能说明

对应前端 `hmdr_statistics` 页面（`web/src/view/hmdrView/hmdr_statistics/index.vue`）：展示目标 Web 服务器配置中声明的反向代理（proxy_pass）服务清单，对单条服务执行行级连通性探测并刷新表格，及导出代理服务清单 Excel 工作簿。

对应 3 个读工具（`Group=read`，默认启用，无副作用，不需要 `confirm`，也不需要配置指纹）：
- `web_server_statistics_get_proxy_service_info`：清单
- `web_server_statistics_connectivity_check`：行级连通性检查
- `web_server_statistics_export_proxy_service_info`：导出工作簿

## 页面操作与 MCP 编排映射

| 前端操作 | 前端 HTTP 接口 | MCP 工具 | 说明 |
|---|---|---|---|
| 目标选择 | `GET /conf/getOptions` | `web_server_config_get_options`（或资源 `heimdallr://web-servers`） | 取目标三元组 |
| 查询代理服务清单 / 刷新表格 | `POST /statistics/getProxyServiceInfo` | `web_server_statistics_get_proxy_service_info` | 返回 `items[]` |
| 行级连通性检查 | `POST /statistics/checkProxyServiceConnectivity`（或同类检查接口） | `web_server_statistics_connectivity_check` | 传目标的 `context-pos` 映射；返回 `info` 与 `_meta` |
| 检查后刷新表格 | 前端重新请求清单接口 | 再次 `web_server_statistics_get_proxy_service_info` | 用最新清单更新全表 |
| 导出 Excel | `POST /statistics/exportProxyServiceInfo` | `web_server_statistics_export_proxy_service_info` | 返回 `{file-name, workbook}`（base64 xlsx） |

编排提示：前端在单行检查成功后通常会重新拉取清单以刷新整表；MCP 编排可用 `connectivity_check` 返回的 `info` 直接更新该行展示，必要时再调 `get_proxy_service_info` 取最新全表。

## 关键概念

### 代理服务视图（ProxyServiceInfoView）

`items[]` 与 `info` 的结构：

| 字段 | 类型 | 说明 |
|---|---|---|
| `server-name` | string | 所属 server 名 |
| `server-port` | int | server 侦听端口 |
| `location` | string | location 路由路径 |
| `if-condition` | string | 所在 if 块的条件（无则空） |
| `proxy-original-url` | string | 配置中原始书写的 proxy_pass 目标 |
| `proxy-uri` | string | 服务实际解析出的代理目标 |
| `proxy-protocol` | string | 代理目标协议：`TCP`、`UDP` 或 `TCP/UDP` |
| `proxy-address` | ProxiedAddressView[] | 代理目标解析出的地址列表 |
| `proxy-service-comment` | string | 描述该服务的注释 |
| `context-pos` | object | `{"config": "<文件>", "context-pos-path": [<索引路径>]}`，proxy_pass 在配置中的位置 |

`ProxiedAddressView`：`domain-name`（string）、`port`（uint16）、`sockets`（SocketView[]）、`resolve-err`（ResolveErrorView，可为空/省略）。
`SocketView`：`ipv4`（string）、`port`（uint16）、`tcp-connectivity`（int）、`udp-connectivity`（int）。
`ResolveErrorView`：`message`、`error`、`code`（均可省略，`code` 为数字错误码）。

### 连通性状态码

| 值 | 含义 |
|---|---|
| `0` | 未知（未探测或探测未得出结果） |
| `1` | 可达 |
| `2` | 不可达 |

展示与解读规则：
- `proxy-protocol` 为 `TCP/UDP` 时需同时解读 `tcp-connectivity` 与 `udp-connectivity` 两个状态；单一协议时只看对应状态。
- `resolve-err` 非空表示域名解析失败：先报告解析错误（`message`/`error`/`code`），此时不应把 `sockets` 为空误报为“不可达”。
- 一个 `proxy-address` 可能有多个 `sockets`（同一域名解析到多个 IPv4）：需逐一解读，不能只取第一条。

### 缓存与 `_meta`

- 成功响应 `_meta` 含 `server`；`web_server_statistics_connectivity_check` 额外含：
  - `cached`（bool）：答案是否来自连通性缓存而非本次真实探测；
  - `stale`（bool）：缓存答案是否已过新鲜窗口、处于过期容忍窗口（因探测门控拒绝新探测而返回）；
  - `checked-at`（string）：本次答案所依据探测的真实执行时间，RFC3339 UTC。
- 读取 `cached=true` 表示答案可能最多旧一个成功 TTL：编排回答时应说明“为缓存结果”，区分“上游不可达”与“上游曾经不可达”。
- 默认缓存参数（可由部署配置调整）：成功 TTL 30s、失败 TTL 5s；探测最小间隔 5s（跨调用方计数）、并发上限 4；配置写成功后相关服务的缓存自动失效。

### 位置字段映射

清单条目和检查响应中为 `context-pos: {config, context-pos-path}`（kebab-case）；转换为 `web_server_statistics_connectivity_check` 入参时必须映射为顶层字段 `config` 与 snake_case 的 `context_pos_path`：

```text
context-pos.config            -> config
context-pos["context-pos-path"] -> context_pos_path
```

## 输入输出

### web_server_statistics_get_proxy_service_info

- 入参：目标三元组（`group_id`、`host_id`、`server_name`）。
- 出参：`{"items": ProxyServiceInfoView[]}`。
- 空清单：配置中无代理服务时 `items` 为空数组；无配置/后端失败时为 `IsError` 错误帧（如 `140401`）。

### web_server_statistics_connectivity_check

- 入参：目标三元组 + `config`（string，必填，来自 `context-pos.config`）+ `context_pos_path`（int[]，来自 `context-pos["context-pos-path"]`，可为空数组表示文件根）。
- 出参：`{"info": ProxyServiceInfoView}`（被探测的服务，`proxy-address` 中携带最新连通性状态）。
- `_meta`：`server`、`cached`、`stale`、`checked-at`。
- 该工具只读、不修改配置、不需要 `confirm` 和 `original_fingerprints`。

### web_server_statistics_export_proxy_service_info

- 入参：目标三元组。
- 出参：`{"file-name": "proxy-services-<serverName>-<时间戳>.xlsx", "workbook": "<标准 base64 的 xlsx 工作簿>"}`。
- 说明：`file-name` 由服务端生成，形如 `proxy-services-<serverName>-<20060102T150405>.xlsx`；前端页面另行拼接 `proxy_service_<group>_<host>_<service>_<ts>.xlsx` 仅作页面展示对照，MCP 编排直接采用响应的 `file-name`。
- `workbook` 为空或后端失败时返回错误帧（如 `140401`）。

## 编排步骤

1. **发现目标**：`web_server_config_get_options`（或资源 `heimdallr://web-servers`）取 `group_id` / `host_id` / `server_name`。
2. **获取清单**：调用 `web_server_statistics_get_proxy_service_info`，从 `items` 中选择目标服务行。
3. **取出位置**：复制目标行的 `context-pos`：`{config, context-pos-path}`。
4. **行级检查**：调用 `web_server_statistics_connectivity_check`，入参为目标三元组 + `config` + `context_pos_path`（由 `context-pos` 映射，snake_case）。
5. **解读结果**：先检查 `resolve-err`（非空则报告解析失败），再按 `proxy-protocol` 解读 `tcp-connectivity` 与 `udp-connectivity`（0/1/2）；同时读取 `_meta` 的 `cached`/`stale`/`checked-at` 描述答案新鲜度。
6. **刷新全表（按需）**：若前端式刷新或需要其它行最新状态，重新调用 `web_server_statistics_get_proxy_service_info`。
7. **导出（按需）**：用户要求导出时调用 `web_server_statistics_export_proxy_service_info`，将 `workbook` 按标准 base64 解码后写入文件，文件名使用响应的 `file-name`；写入磁盘前确认路径与用户意愿。
8. **报告**：如实说明可达性、协议、缓存状态、探测时间与解析错误，不擅自修改配置。

## 调用示例

### 查询代理服务清单

```json
{
  "name": "web_server_statistics_get_proxy_service_info",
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
  "items": [
    {
      "server-name": "web-a",
      "server-port": 8080,
      "location": "/api",
      "if-condition": "",
      "proxy-original-url": "http://upstream-api",
      "proxy-uri": "http://upstream-api",
      "proxy-protocol": "TCP",
      "proxy-address": [
        {
          "domain-name": "upstream-api",
          "port": 80,
          "sockets": [
            {
              "ipv4": "203.0.113.11",
              "port": 80,
              "tcp-connectivity": 1,
              "udp-connectivity": 0
            }
          ]
        }
      ],
      "proxy-service-comment": "api backend",
      "context-pos": {
        "config": "nginx.conf",
        "context-pos-path": [8, 12, 0]
      }
    }
  ]
}
```

（示例中的地址为 RFC 5737 文档保留地址，不代表任何真实环境。）

### 行级连通性检查

```json
{
  "name": "web_server_statistics_connectivity_check",
  "arguments": {
    "group_id": 1,
    "host_id": 2,
    "server_name": "web-a",
    "config": "nginx.conf",
    "context_pos_path": [8, 12, 0]
  }
}
```

预期返回（摘录）：

```json
{
  "info": {
    "server-name": "web-a",
    "location": "/api",
    "proxy-protocol": "TCP",
    "proxy-address": [
      {
        "domain-name": "upstream-api",
        "port": 80,
        "sockets": [
          {
            "ipv4": "203.0.113.11",
            "port": 80,
            "tcp-connectivity": 2,
            "udp-connectivity": 0
          }
        ]
      }
    ],
    "context-pos": {
      "config": "nginx.conf",
      "context-pos-path": [8, 12, 0]
    }
  }
}
```

结果 `_meta` 摘要示意：

```json
{
  "server": "heimdallr-mcp",
  "cached": false,
  "stale": false,
  "checked-at": "<RFC3339 UTC>"
}
```

（`checked-at` 为占位符，实际为服务端返回的 RFC3339 UTC 时间。）

### 导出 Excel 工作簿

```json
{
  "name": "web_server_statistics_export_proxy_service_info",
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
  "file-name": "proxy-services-web-a-<时间戳>.xlsx",
  "workbook": "UEsDBBQABgAIAAAAIQ...（标准 base64，省略）"
}
```

编排：把 `workbook` 做 base64 解码得到 xlsx 字节后写入磁盘，文件名使用 `file-name`（`<时间戳>` 为占位符，实际为服务端生成的 `20060102T150405` 格式值）。

## 失败回退与降级

- **入参错误（`140201`）**：
  - `the web server name must not be empty` → 重新 `web_server_config_get_options` 取 `server_name`；
  - `the configuration file name must not be empty, use the read tools to list the configuration tree first` → 检查是否把 `context-pos` 映射成了 `config` + `context_pos_path`（少传 `config` 会被拒绝）。
- **探测失败/超时**：返回错误帧时读取 `_meta["error-code"]`、`error-namespace`、`retryable` 与原因链；若 `retryable=true`，按 `_meta["retry-after"]`（无则退避）最多重试一次；仍失败则如实报告，不编造可达性。
- **限流（`140301`，429）**：探测门控或上游限流；读取 `retry-after` 等待后重试一次；仍限流则报告并建议稍后再查。
- **缓存陈旧**：`cached=true` 或 `stale=true` 时说明结果来自缓存/容忍窗口及 `checked-at`；若用户需要最新状态，等待缓存窗口或重复调用（受最小探测间隔限制，不要密集轮询）。
- **配置刚刚写入**：写工具成功后服务端会自动 `Invalidate` 相关服务缓存，再次检查会重新探测，无需额外操作；重读配置使用 `web_server_config_get`。
- **`resolve-err` 非空**：先报告解析错误（`message`/`error`/`code`），不要误报为“上游不可达”；建议用户检查域名/上游配置。
- **导出结果过大或截断**：`workbook` 为大体积 base64，注意上下文占用与内存，建议尽快解码落盘，不要把整段 base64 回显给用户；写入失败/无写盘权限时报告并征求用户提供保存路径。
- **工具不在 `tools/list`**：说明当前部署未开启读能力（`methods.read-enabled=false`）或被白名单裁剪，降级为如实告知，不重复调用。

## 注意事项

- **只读无需确认**：三个统计工具均不需要 `confirm` 与 `original_fingerprints`；不要模仿写工具传入这些字段（schema 为 closed object，多余字段会被拒绝）。
- **字段映射**：请求用 `server_name`（MCP 统一命名），统计视图字段保持 kebab-case（`server-name`、`tcp-connectivity`、`context-pos-path` 等）；`context-pos` 需转换后作为 `config` 与 `context_pos_path` 传入 `connectivity_check`。
- **协议解读**：`proxy-protocol` 为 `TCP/UDP` 时同时解读 TCP 与 UDP 状态；`0` 表示未知而非不可达。
- **缓存新鲜度**：`cached=true`/`stale=true` 必须在回答中说明；`checked-at` 是实际探测时间，不是当前时间。
- **不写死环境信息**：示例地址、`checked-at`、导出时间戳均为占位示意；实际部署以调用结果为准。
- **不泄露凭据**：登录凭据（账号密码、验证码、API Key、API Secret）只在授权页输入；API 服务签发的 x-token 仅保存在 MCP 服务端进程内存并绑定当前会话，客户端不持有不传递；凭据不进入工具入参、输出或文档。
- **不修改配置**：统计与检查只读；若需要修复 proxy_pass，先向用户报告结果并走 [conf-struct](conf-struct.md) 的写流程（需确认、指纹与重读）。
