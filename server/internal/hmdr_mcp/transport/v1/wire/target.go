package wire

// WebServerTarget names the web server a tool works on.
//
// The three fields are flat rather than nested in a sub-object: a model
// writing a call against the common case, a server name, should not have to
// build a two-level object for it.
type WebServerTarget struct {
	GroupID    uint   `json:"group_id" jsonschema:"the identifier of the group that owns the web server, required: read it with web_server_config_get_options\n\n中文：拥有该 Web 服务器的分组标识符，必填：通过 web_server_config_get_options 读取"`
	HostID     uint   `json:"host_id" jsonschema:"the identifier of the host that owns the web server, required: read it with web_server_config_get_options\n\n中文：拥有该 Web 服务器的主机标识符，必填：通过 web_server_config_get_options 读取"`
	ServerName string `json:"server_name" jsonschema:"the nginx server name of the web server, as web_server_config_get_options lists it\n\n中文：Web 服务器的 nginx server 名称，与 web_server_config_get_options 列出的值一致"`
}

// ContextPos points at one context of one configuration file.
type ContextPos struct {
	Config         string `json:"config" jsonschema:"the configuration file the context lives in, for example nginx.conf\n\n中文：上下文所在的配置文件，例如 nginx.conf"`
	ContextPosPath []int  `json:"context_pos_path" jsonschema:"the index of the context at each level of the file; an empty array refers to the file root, while writes reject an empty path (except changing enabled state)\n\n中文：上下文在文件各层级中的索引路径；空数组表示文件根，写工具拒绝空路径（启停状态切换除外）"`
}
