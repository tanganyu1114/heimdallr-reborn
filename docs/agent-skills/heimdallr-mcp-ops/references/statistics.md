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

编排提示：单行检查结果可直接用响应 `info` 更新该行展示；需要整表最新状态时再调用 `get_proxy_service_info`。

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
| `context-pos` | object | `{"config": "<文件>", "context-pos-path": [<索引路径>]}`，proxy_pass 在配置中的位置；`context-pos-path` 非空，始终指向 `proxy_pass` 上下文，可作为 `context_pos_path` 传给 `web_server_statistics_connectivity_check` |
| `proxy-tls-client` | object | 反向代理客户端双向 TLS 摘要（`proxy-tls-client`：`enabled`、`certificate`、`certificate-key`），上游 mTLS 配置摘要，始终存在 |
| `server-tls` | object | 所属 server 的 HTTPS 配置摘要（`server-tls`：`enabled`、`certificate`、`certificate-key`），始终存在 |

`ProxiedAddressView`：`domain-name`（string）、`port`（uint16）、`sockets`（SocketView[]）、`resolve-err`（ResolveErrorView，可为空/省略）。
`SocketView`：`ipv4`（string）、`port`（uint16）、`tcp-connectivity`（int）、`udp-connectivity`（int）。
`ResolveErrorView`：`message`、`error`、`code`（均可省略，`code` 为数字错误码）。

`proxy-tls-client` / `server-tls` 均为摘要，只含 `enabled`（bool，是否启用）与 `certificate` / `certificate-key`（string[]，`proxy_ssl_certificate`/`proxy_ssl_certificate_key` 或 `ssl_certificate`/`ssl_certificate_key` 声明的 crt/key 文件路径，按声明顺序，未启用或未声明时为空并省略），其余 TLS 指令（如 `verify`、`protocols`、`ciphers`）不输出；`server-tls` 仅 HTTP server 有效，stream server 恒为 `enabled=false` 的空摘要。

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
- 连通性字段与 `_meta` 语义未随 TLS 摘要字段变化：`ProxyServiceInfoView` 不新增连通性字段，缓存只影响 socket 已有的 `tcp-connectivity` / `udp-connectivity` 取值。

### 位置字段映射

清单条目和检查响应中为 `context-pos: {config, context-pos-path}`（kebab-case）；转换为 `web_server_statistics_connectivity_check` 入参时必须映射为顶层字段 `config` 与 snake_case 的 `context_pos_path`：

```text
context-pos.config            -> config
context-pos["context-pos-path"] -> context_pos_path
```

## 可视化展示

`配置结构` / `配置详情（Nginx 配置文本）` 双视图切换仅用于配置结构展示/配置编辑（`conf-struct`）的 nginx 配置上下文，不适用于代理服务清单、连通性检查或导出工作簿；统计结果使用摘要 bullet + Markdown 表格，导出使用文件产物报告。

### 代理服务清单

建议先给摘要表，列过宽时再拆为摘要表 + 单项详情列表（响应字段名保持 kebab-case）：

| # | server-name:port | location | if-condition | proxy-protocol | proxy-uri | 连通性摘要 | context-pos |
|---|---|---|---|---|---|---|---|
| 1 | web-a:8080 | /api | - | TCP | http://upstream-api | 待检查 | `nginx.conf` `[8,12,0]` |

说明：`if-condition` 为空时显示 `-`；`context-pos` 展示 `config` 与 `context-pos-path`（后者非空，指向 `proxy_pass` 上下文），传给 `web_server_statistics_connectivity_check` 前按上文“位置字段映射”转换。

### 连通性检查结果

先用 bullet 说明目标、协议、解析与缓存元数据，再用 Socket 表格展示明细：

- 目标：`web-a:8080 /api`（`nginx.conf` `[8,12,0]`）
- 协议：`TCP`
- 解析：正常（若 `resolve-err` 非空，先按“展示与解读规则”报告解析错误）
- 缓存：`cached=false`、`stale=false`、`checked-at=<RFC3339 UTC>`（按实际 `_meta` 说明）

| domain-name | port | ipv4 | port | tcp-connectivity | udp-connectivity |
|---|---|---|---|---|---|
| upstream-api | 80 | 203.0.113.11 | 80 | 1（可达） | 0（未知） |

说明：状态码转写为 `0 未知` / `1 可达` / `2 不可达`；协议解读与多地址/多 socket 处理见上文“展示与解读规则”。

### 导出工作簿

按文件产物报告：说明 `file-name`、保存路径与简短摘要；`workbook` 的 base64 仅用于解码落盘，不贴入回答；写入磁盘前按既有流程确认路径与用户意愿。

工作簿固定 12 列：原有 8 列（反向代理服务描述、名称、侦听端口、路由路径、特殊判断条件、被反向代理原始 URL、协议、地址集）与 4 个 TLS 列（反向代理mTLS客户端证书、反向代理mTLS客户端私钥、服务端HTTPS证书、服务端HTTPS私钥）；TLS 列取 `proxy-tls-client` / `server-tls` 的路径，多证书按换行拼接，未启用或无内容写 `-`。导出只读取配置，不触发连通性探测。

### Mermaid 拓扑（可选）

仅在用户明确要求关系图、节点较少（建议不超过约 20 个）且确认客户端支持 Mermaid 时作为补充展示，并同时提供文本/表格降级；其余边界见 SKILL.md“Mermaid 与富文本边界”：

```mermaid
flowchart LR
  A["web-a:8080 /api"] -->|TCP proxy_pass| B["upstream-api:80"]
```

说明：节点内容取自 `proxy-uri` / `proxy-address` 等实际字段，不使用真实环境地址。

## 输入输出

### web_server_statistics_get_proxy_service_info

- 入参：目标三元组（`group_id`、`host_id`、`server_name`）。
- 出参：`{"items": ProxyServiceInfoView[]}`（含 `proxy-tls-client`、`server-tls` 摘要）。
- 空清单：配置中无代理服务时 `items` 为空数组；无配置/后端失败时为 `IsError` 错误帧（如 `140401`）。

### web_server_statistics_connectivity_check

- 入参：目标三元组 + `config`（string，必填，来自 `context-pos.config`）+ `context_pos_path`（int[]，必填，来自 `context-pos["context-pos-path"]`；必须指向 `proxy_pass` 上下文，空数组 `[]` 会解析到文件根并因类型不匹配而失败；字段不可省略，缺失会在 MCP schema 层以 `InvalidParams` `-32602` 被拒绝）。
- 出参：`{"info": ProxyServiceInfoView}`（被探测的服务，`proxy-address` 中携带最新连通性状态，含 `proxy-tls-client` 与 `server-tls` 摘要）。
- `_meta`：`server`、`cached`、`stale`、`checked-at`（含义见“缓存与 `_meta`”）。

### web_server_statistics_export_proxy_service_info

- 入参：目标三元组。
- 出参：`{"file-name": "proxy-services-<serverName>-<时间戳>.xlsx", "workbook": "<标准 base64 的 xlsx 工作簿>"}`。
- 说明：`file-name` 由服务端生成，形如 `proxy-services-<serverName>-<20060102T150405>.xlsx`；前端页面另行拼接 `proxy_service_<group>_<host>_<service>_<ts>.xlsx` 仅作页面展示对照，MCP 编排直接采用响应的 `file-name`；工作簿含 8 基础列 + 4 个 TLS 路径列（见“导出工作簿”）。
- `workbook` 为空或后端失败时返回错误帧（如 `140401`）。

## 编排步骤

1. **发现目标**：`web_server_config_get_options`（或资源 `heimdallr://web-servers`）取 `group_id` / `host_id` / `server_name`。
2. **获取清单**：调用 `web_server_statistics_get_proxy_service_info`，从 `items` 中选择目标服务行。
3. **取出位置**：复制目标行的 `context-pos`：`{config, context-pos-path}`。
4. **行级检查**：调用 `web_server_statistics_connectivity_check`，入参为目标三元组 + 按“位置字段映射”转换后的 `config` 与 `context_pos_path`。
5. **解读结果**：按“展示与解读规则”“缓存与 `_meta`”解读响应与 `_meta`。
6. **刷新全表（按需）**：需要其它行最新状态时重新调用 `web_server_statistics_get_proxy_service_info`。
7. **导出（按需）**：用户要求导出时调用 `web_server_statistics_export_proxy_service_info`，按“导出工作簿”规则落盘并报告。
8. **报告**：如实说明可达性、协议、缓存状态、探测时间与解析错误，不擅自修改配置。

## 调用示例

以下示例中的 `group_id`、`host_id`、`context_pos_path` 索引与时间戳均为占位示意。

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
      },
      "proxy-tls-client": {
        "enabled": true,
        "certificate": ["/etc/nginx/certs/upstream-client.crt"],
        "certificate-key": ["/etc/nginx/certs/upstream-client.key"]
      },
      "server-tls": {
        "enabled": true,
        "certificate": ["/etc/nginx/certs/web-a.crt"],
        "certificate-key": ["/etc/nginx/certs/web-a.key"]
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

（`<时间戳>` 为服务端生成的 `20060102T150405` 格式值；落盘规则见“导出工作簿”。）

## 失败回退与降级

- **入参错误（`140201`）**：
  - 目标三元组错误按 SKILL.md“目标三元组”修正并重新 `web_server_config_get_options` 取值；
  - `the configuration file name must not be empty, use the read tools to list the configuration tree first` → 检查是否把 `context-pos` 映射成了 `config` + `context_pos_path`（少传 `config` 会被拒绝）。
- **探测失败/超时**：返回错误帧时读取 `_meta["error-code"]`、`error-namespace`、`retryable` 与原因链；`retryable=true` 时按 SKILL.md“错误帧”重试规则处理，仍失败则如实报告，不编造可达性。
- **限流（`140301`，429）**：探测门控或上游限流；读取 `retry-after` 等待后重试一次；仍限流则报告并建议稍后再查。
- **缓存陈旧**：按“缓存与 `_meta`”说明结果来源与 `checked-at`；用户需要最新状态时，等待缓存窗口或按最小探测间隔重复调用，不密集轮询。
- **配置刚刚写入**：服务端会自动使相关服务缓存失效，再次检查会重新探测；重读配置使用 `web_server_config_get`。
- **`resolve-err` 非空**：按“展示与解读规则”报告解析错误，不误报为“上游不可达”；建议检查域名/上游配置。
- **导出结果过大或写入失败**：`workbook` 体积大，注意上下文占用；写入失败或无权限时报告并征求用户提供可写路径。
- **工具不在 `tools/list`**：说明当前部署未开启读能力（`methods.read-enabled=false`）或被白名单裁剪，降级为如实告知，不重复调用。

## 注意事项

- **只读工具入参**：三个统计工具不接收 `confirm` 与 `original_fingerprints`（schema 为 closed object，多余字段会被拒绝）；只读语义见上文“功能说明”。
- **解读与缓存**：协议解读、状态码与缓存新鲜度按上文“展示与解读规则”“缓存与 `_meta`”执行。
- **不写死环境信息**：示例地址、`checked-at`、导出时间戳均为占位示意；实际部署以调用结果为准。
- **不泄露凭据**：遵循 SKILL.md“认证（登录与凭据）”；凭据不进入工具入参、输出或文档。
- **不修改配置**：统计与检查只读；若需要修复 proxy_pass，先向用户报告结果并走 [conf-struct](conf-struct.md) 的写流程（需确认、指纹与重读）。
