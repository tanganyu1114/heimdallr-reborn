package wire

// NewContextMeta describes a context to create.
//
// The type refers to itself through Children, which the SDK cannot express in
// a derived schema; the tools whose request carries it register with the hand
// written schema of schema.go.
type NewContextMeta struct {
	Enabled      bool             `json:"enabled,omitempty" jsonschema:"whether the new context is enabled, an enabled context is written to the configuration"`
	ContextType  string           `json:"context_type" jsonschema:"the nginx context type, for example location, server, upstream or directive"`
	ContextValue string           `json:"context_value,omitempty" jsonschema:"the value of the context, for example the location path or the directive text"`
	Children     []NewContextMeta `json:"children,omitempty" jsonschema:"the children of the new context, in configuration order"`
}

// GetOptionsRequest carries no argument: the tree tool reads everything.
type GetOptionsRequest struct{}

// GetOptionsResponse is the group, host and web server tree the targeted tools
// point at.
type GetOptionsResponse struct {
	Options []GroupMetaView `json:"options" jsonschema:"the group, host and web server tree, pass a group id, a host id and a server name to the other tools"`
}

// GetTextLinesRequest asks for the text lines of one configuration.
type GetTextLinesRequest struct {
	WebServerTarget
}

// GetContextTextLinesRequest asks for the text lines of one context.
type GetContextTextLinesRequest struct {
	WebServerTarget
	ContextPos
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration"`
}

// TextLinesResponse is the answer of the tools that read configuration text.
type TextLinesResponse struct {
	Lines string `json:"lines" jsonschema:"the configuration text, one statement per line"`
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
	Config               any               `json:"config" jsonschema:"the parsed configuration tree, one object per context"`
	OriginalFingerprints map[string]string `json:"original-fingerprints" jsonschema:"the fingerprints of the files the configuration was parsed from, send them back to every write"`
}

// GetIncludedRequest asks for the include paths reachable from one context.
type GetIncludedRequest struct {
	WebServerTarget
	ContextPos
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration"`
}

// IncludedResponse is the answer of the include lookup.
type IncludedResponse struct {
	Paths []string `json:"paths" jsonschema:"the configuration files the include directives of the context pull in"`
}

// SearchContextPositionsRequest asks where a keyword appears in a configuration.
type SearchContextPositionsRequest struct {
	WebServerTarget
	Keywords             string            `json:"keywords" jsonschema:"the text to look for"`
	IsRegexpRule         bool              `json:"is_regexp_rule,omitempty" jsonschema:"whether keywords is a regular expression"`
	IsOnlyInCurrent      bool              `json:"is_only_in_current,omitempty" jsonschema:"whether only the starting positions are searched, not their children"`
	StartingPositionList []ContextPos      `json:"starting_position_list,omitempty" jsonschema:"the positions the search starts at, empty to search the whole configuration"`
	OriginalFingerprints map[string]string `json:"original_fingerprints,omitempty" jsonschema:"the fingerprints web_server_config_get returned; omit them to read the current configuration"`
}

// SearchContextPositionsResponse is the answer of the position search.
type SearchContextPositionsResponse struct {
	Positions []ContextPos `json:"positions" jsonschema:"the positions of the contexts that match the keywords"`
}
