package wire

// WebServerTarget names the web server a tool works on.
//
// The three fields are flat rather than nested in a sub-object: a model
// writing a call against the common case, a server name, should not have to
// build a two-level object for it.
type WebServerTarget struct {
	GroupID    uint   `json:"group_id,omitempty" jsonschema:"the identifier of the group that owns the web server, omit it when unknown"`
	HostID     uint   `json:"host_id,omitempty" jsonschema:"the identifier of the host that owns the web server, omit it when unknown"`
	ServerName string `json:"server_name" jsonschema:"the nginx server name of the web server, as web_server_config_get_options lists it"`
}

// ContextPos points at one context of one configuration file.
type ContextPos struct {
	Config         string `json:"config" jsonschema:"the configuration file the context lives in, for example nginx.conf"`
	ContextPosPath []int  `json:"context_pos_path,omitempty" jsonschema:"the index of the context at each level of the file, empty for the file itself"`
}
