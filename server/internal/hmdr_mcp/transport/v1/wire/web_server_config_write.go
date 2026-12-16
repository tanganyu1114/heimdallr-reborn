package wire

// WriteResponse is the answer of every configuration write.
type WriteResponse struct {
	ServerName string `json:"server-name" jsonschema:"the web server the write touched"`
	Operation  string `json:"operation" jsonschema:"the operation that was applied"`
	Succeeded  bool   `json:"succeeded" jsonschema:"whether the backend applied the change"`
	Message    string `json:"message" jsonschema:"the next step to confirm the change"`
}

// Confirm stays an optional argument of every write on purpose: a call that
// omits it has to reach the service, which answers ErrConfirmRequired with the
// instruction to repeat the call. A required field would be refused by the
// schema with a protocol error the model cannot act on.

// InsertWithCloneRequest copies an existing context to a new position.
type InsertWithCloneRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the copy is inserted at"`
	CloneContext         ContextPos        `json:"clone_context" jsonschema:"the context to copy"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the copied context is inserted disabled"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// InsertWithNewRequest inserts a newly described context.
type InsertWithNewRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the new context is inserted at"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context to insert"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the new context is inserted disabled"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// RemoveRequest deletes one context.
type RemoveRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to delete"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// UpdateConfigRequest replaces the whole configuration of one web server.
type UpdateConfigRequest struct {
	WebServerTarget
	Data                 string            `json:"data" jsonschema:"the whole configuration as nginx text, it replaces the files the server was parsed from"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// ModifyContextValueRequest rewrites the value of one context.
type ModifyContextValueRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to rewrite"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context that replaces the value of the position"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the rewritten context is disabled"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// ModifyWithCloneRequest overwrites one context with a copy of another.
type ModifyWithCloneRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context that is overwritten"`
	CloneContext         ContextPos        `json:"clone_context" jsonschema:"the context to copy over the position"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the overwritten context is disabled"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// ChangeEnabledStateRequest enables or disables one context.
type ChangeEnabledStateRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context to enable or disable"`
	Enabled              bool              `json:"enabled" jsonschema:"true to enable the context, false to disable it"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// ModifyWithNewRequest overwrites one context with a newly described one.
type ModifyWithNewRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position of the context that is overwritten"`
	NewContext           NewContextMeta    `json:"new_context" jsonschema:"the context that replaces the position"`
	DisableTheTarget     bool              `json:"disable_the_target,omitempty" jsonschema:"whether the new context is disabled"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}

// MoveRequest relocates one context.
type MoveRequest struct {
	WebServerTarget
	Position             ContextPos        `json:"position" jsonschema:"the position the context is moved to"`
	MovedContext         ContextPos        `json:"moved_context" jsonschema:"the context to move"`
	OriginalFingerprints map[string]string `json:"original_fingerprints" jsonschema:"the fingerprints web_server_config_get returned, required for every write"`
	Confirm              bool              `json:"confirm,omitempty" jsonschema:"must be true: the call changes a live nginx configuration"`
}
