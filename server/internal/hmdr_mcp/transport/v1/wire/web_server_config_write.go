package wire

// WriteResponse is the answer of every configuration write.
type WriteResponse struct {
	ServerName string `json:"server-name" jsonschema:"the web server the write touched\n\n中文：本次写入所涉及的 Web 服务器"`
	Operation  string `json:"operation" jsonschema:"the operation that was applied\n\n中文：已执行的操作名称"`
	Succeeded  bool   `json:"succeeded" jsonschema:"whether the backend applied the change\n\n中文：后端是否应用了本次变更"`
	Message    string `json:"message" jsonschema:"the next step to confirm the change\n\n中文：用于确认变更生效的下一步提示"`
}

// Confirm stays an optional argument of every write on purpose: a call that
// omits it has to reach the service, which answers ErrConfirmRequired with the
// instruction to repeat the call. A required field would be refused by the
// schema with a protocol error the model cannot act on.

// InsertWithCloneRequest copies an existing context to a new position.
type InsertWithCloneRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the copy is inserted at\n\n中文：副本插入的位置"`
	CloneContext         ContextPos        `json:"clone_context" jsonschema:"the context to copy\n\n中文：要复制的上下文"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the copied context is inserted disabled\n\n中文：插入的副本上下文是否处于禁用状态"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// InsertWithNewRequest inserts a newly described context.
type InsertWithNewRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the new context is inserted at\n\n中文：新上下文插入的位置"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context to insert\n\n中文：要插入的上下文"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the new context is inserted disabled\n\n中文：插入的新上下文是否处于禁用状态"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// RemoveRequest deletes one context.
type RemoveRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to delete\n\n中文：要删除的上下文位置"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// UpdateConfigRequest replaces the whole configuration of one web server.
type UpdateConfigRequest struct {
	WebServerTarget
	Data                 string            `json:"data" jsonschema:"the whole configuration tree encoded as JSON, using the same structure as the config returned by web_server_config_get; it replaces the files the server was parsed from\n\n中文：以 JSON 编码的整份配置树，结构与 web_server_config_get 返回的 config 一致，将替换解析该服务器时所用的文件"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// ModifyContextValueRequest rewrites the value of one context.
type ModifyContextValueRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to rewrite\n\n中文：要改写的上下文位置"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context that replaces the value of the position\n\n中文：用于替换该位置上下文值的新上下文"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the rewritten context is disabled\n\n中文：改写后的上下文是否处于禁用状态"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// ModifyWithCloneRequest overwrites one context with a copy of another.
type ModifyWithCloneRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context that is overwritten\n\n中文：被覆盖的上下文位置"`
	CloneContext         ContextPos        `json:"clone_context" jsonschema:"the context to copy over the position\n\n中文：用于覆盖该位置的源上下文"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the overwritten context is disabled\n\n中文：覆盖后的上下文是否处于禁用状态"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// ChangeEnabledStateRequest enables or disables one context.
type ChangeEnabledStateRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to enable or disable\n\n中文：要启用或禁用的上下文位置"`
	Enabled              bool              `json:"enabled" jsonschema:"true to enable the context, false to disable it\n\n中文：true 表示启用该上下文，false 表示禁用"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// ModifyWithNewRequest overwrites one context with a newly described one.
type ModifyWithNewRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context that is overwritten\n\n中文：被覆盖的上下文位置"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context that replaces the position\n\n中文：用于替换该位置的上下文"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the new context is disabled\n\n中文：新上下文是否处于禁用状态"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}

// MoveRequest relocates one context.
type MoveRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the context is moved to\n\n中文：上下文移动到的目标位置"`
	MovedContext         ContextPos        `json:"moved_context" jsonschema:"the context to move\n\n中文：要移动的上下文"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置"`
}
