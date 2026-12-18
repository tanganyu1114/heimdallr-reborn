# 错误码
Heimdallr错误码列表，由 `codegen -type=int -fullname=Heimdallr -namespace=Heimdallr -doc-output=../../../docs/guide/zh-CN/api/error_code_generated.md -wrapper` 命令生成，不要对此文件做任何更改。
## 功能说明
如果返回结果中存在 `code` 字段，则表示调用 API 接口失败。例如：
```json
{
  "code": 100101,
  "message": "Database error"
}
```
上述返回中 `code` 表示错误码，`message` 表示该错误的具体信息。每个错误同时也对应一个 HTTP 状态码，比如上述错误码对应了 HTTP 状态码 500(Internal Server Error)。
## 错误码列表
Heimdallr 系统支持的错误码列表如下：

| Identifier | Code | HTTP Code | Description | Reference |
| ---------- | ---- | --------- | ----------- | --------- |
| ErrReserved | 1 | 500 | Reserved placeholder of the Heimdallr code space, it is never returned to a caller |  |
| ErrUnknown | 140001 | 500 | Contact the Heimdallr administrator with the error details for investigation |  |
| ErrAuthTokenMissing | 140101 | 401 | Sign in to Heimdallr through the authorization page with an account or a personal API key, then repeat the request |  |
| ErrAuthTokenInvalid | 140102 | 401 | Sign in again through the authorization page with an account or a personal API key, then repeat the request |  |
| ErrAuthTokenExpired | 140103 | 401 | Renew the Heimdallr sign-in through the authorization page with an account or a personal API key, then repeat the request |  |
| ErrPermissionDenied | 140104 | 403 | Ask the Heimdallr administrator to grant the Casbin policy of that operation to the caller |  |
| ErrAuthRequired | 140105 | 401 | Complete the Heimdallr sign-in through the authorization page with an account or a personal API key, then repeat the tool call |  |
| ErrInvalidArgument | 140201 | 400 | Check the tool arguments against the input schema of the tool and repeat the call |  |
| ErrConfirmRequired | 140202 | 400 | Repeat the call with the confirm argument set to true to accept the state change |  |
| ErrProbeThrottled | 140301 | 429 | Retry the connectivity check at or after the retry-after instant of the answer |  |
| ErrBackendError | 140401 | 500 | Contact the Heimdallr administrator with the error details for investigation |  |
| ErrBackendUnavailable | 140402 | 503 | Retry the call after the Heimdallr backend becomes reachable again |  |

