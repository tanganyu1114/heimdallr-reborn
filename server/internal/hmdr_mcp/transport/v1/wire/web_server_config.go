package wire

// NewContextMeta describes a context to create.
//
// The type refers to itself through Children, which the SDK cannot express in
// a derived schema; the tools whose request carries it register with the hand
// written schema of schema.go.
type NewContextMeta struct {
	Enabled      bool             `json:"enabled,omitempty" jsonschema:"whether the new context is enabled, an enabled context is written to the configuration\n\n中文：新上下文是否启用，启用的上下文会写入配置"`
	ContextType  string           `json:"context_type" jsonschema:"the nginx context type, for example location, server, upstream or directive\n\n中文：nginx 上下文类型，例如 location、server、upstream 或 directive"`
	ContextValue string           `json:"context_value,omitempty" jsonschema:"the value of the context, for example the location path or the directive text\n\n中文：上下文的值，例如 location 路径或 directive 指令文本"`
	Children     []NewContextMeta `json:"children,omitempty" jsonschema:"the children of the new context, in configuration order\n\n中文：新上下文的子节点，按配置中的顺序排列"`
}

// GetOptionsRequest carries no argument: the tree tool reads everything.
type GetOptionsRequest struct{}

// GetOptionsResponse is the group, host and web server tree the targeted tools
// point at.
type GetOptionsResponse struct {
	Options []GroupMetaView `json:"options" jsonschema:"the group, host and web server tree, pass a group id, a host id and a server name to the other tools\n\n中文：分组、主机与 Web 服务器树，将其中的 group id、host id 和 server name 传给其他工具"`
}

// GetTextLinesRequest asks for the text lines of one configuration.
type GetTextLinesRequest struct {
	WebServerTarget
}

// GetContextTextLinesRequest asks for the text lines of one context.
type GetContextTextLinesRequest struct {
	WebServerTarget
	ContextPos
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration\n\n中文：web_server_config_get 返回的指纹；省略时读取当前配置"`
}

// TextLinesResponse is the answer of the tools that read configuration text.
type TextLinesResponse struct {
	Lines string `json:"lines" jsonschema:"the configuration text, one statement per line\n\n中文：配置文本，每行一条语句"`
}

// GetConfigRequest asks for the parsed configuration of one web server.
type GetConfigRequest struct {
	WebServerTarget
}

// GetConfigResponse is the parsed configuration together with the fingerprints
// the write tools have to send back.
//
// Config is declared as an opaque JSON document rather than a json.RawMessage
// field: the SDK infers the output schema from the Go type, and it would
// describe a RawMessage (a byte slice) as an array of integers, while the
// answer is the parsed tree. An empty interface carries no restriction, so
// only the raw document restricts the actual shape.
type GetConfigResponse struct {
	Config               any               `json:"config" jsonschema:"the parsed configuration tree, one object per context\n\n中文：解析后的配置树，每个上下文对应一个对象"`
	OriginalFingerprints map[string]string `json:"original-fingerprints" jsonschema:"the fingerprints of the files the configuration was parsed from, send them back to every write\n\n中文：配置解析所依据文件的指纹，每次写操作都需要将其回传"`
}

// GetIncludedRequest asks for the include paths reachable from one context.
type GetIncludedRequest struct {
	WebServerTarget
	ContextPos
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration\n\n中文：web_server_config_get 返回的指纹；省略时读取当前配置"`
}

// IncludedResponse is the answer of the include lookup.
type IncludedResponse struct {
	Paths []string `json:"paths" jsonschema:"the configuration files the include directives of the context pull in\n\n中文：该上下文的 include 指令所引入的配置文件"`
}

// SearchContextPositionsRequest asks where a keyword appears in a configuration.
type SearchContextPositionsRequest struct {
	WebServerTarget
	Keywords             string            `json:"keywords" jsonschema:"the text to look for\n\n中文：要查找的文本"`
	IsRegexpRule         bool              `json:"is_regexp_rule,omitempty" jsonschema:"whether keywords is a regular expression\n\n中文：keywords 是否为正则表达式"`
	IsOnlyInCurrent      bool              `json:"is_only_in_current,omitempty" jsonschema:"whether to search only the current configuration file without entering the files it includes\n\n中文：是否仅在当前配置文件内搜索，不进入被 include 引入的配置文件"`
	StartingPositionList []ContextPos      `json:"starting_position_list" jsonschema:"the positions the search starts at, at least one position is required; the search descends from the children of each position, and an empty context_pos_path starts from the children of the configuration file root\n\n中文：搜索的起始位置列表，至少需要一个起始位置；搜索从各起始位置的子节点向下级联，context_pos_path 为空数组时从配置文件根的子节点开始搜索"`
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration\n\n中文：web_server_config_get 返回的指纹；省略时读取当前配置"`
}

// SearchContextPositionsResponse is the answer of the position search.
type SearchContextPositionsResponse struct {
	Positions []ContextPos `json:"positions" jsonschema:"the positions of the contexts that match the keywords\n\n中文：文本匹配关键字的上下文位置"`
}
