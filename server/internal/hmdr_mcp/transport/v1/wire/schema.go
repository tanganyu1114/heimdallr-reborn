package wire

import (
	"github.com/google/jsonschema-go/jsonschema"
)

// The tools whose request carries a NewContextMeta register with an explicit
// input schema instead of the derived one.
//
// The SDK derives the schema of a tool from the Go type of its request, but it
// refuses a type that refers to itself, and NewContextMeta carries its own
// children. The recursion is therefore expressed with the $defs/$ref pair the
// JSON schema specification provides for it, and every other tool keeps the
// derived schema.

// newContextDefinition is the $defs key the recursive node is published under.
const newContextDefinition = "new_context"

// NewContextToolInputSchema returns the input schema of insert_with_new,
// modify_context_value and modify_with_new.
//
// The property names, the required sets and the descriptions mirror the Go
// types of web_server_config_write.go; the two must be kept in sync.
func NewContextToolInputSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Defs: map[string]*jsonschema.Schema{
			newContextDefinition: newContextNodeSchema(),
		},
		Properties: map[string]*jsonschema.Schema{
			"group_id": {
				Type:        "integer",
				Description: "the identifier of the group that owns the web server, omit it when unknown",
			},
			"host_id": {
				Type:        "integer",
				Description: "the identifier of the host that owns the web server, omit it when unknown",
			},
			"server_name": {
				Type:        "string",
				Description: "the nginx server name of the web server, as web_server_config_get_options lists it",
			},
			"position": {
				Type:        "object",
				Description: "the position the new context is written at",
				Properties: map[string]*jsonschema.Schema{
					"config": {
						Type:        "string",
						Description: "the configuration file the context lives in, for example nginx.conf",
					},
					"context_pos_path": {
						Type:        "array",
						Description: "the index of the context at each level of the file, empty for the file itself",
						Items:       &jsonschema.Schema{Type: "integer"},
					},
				},
				Required:             []string{"config"},
				AdditionalProperties: closedObject(),
			},
			"new_context": {
				Ref:         "#/$defs/" + newContextDefinition,
				Description: "the context that is written at the position",
			},
			"disable_the_target": {
				Type:        "boolean",
				Description: "whether the new context is disabled",
			},
			"original_fingerprints": {
				Type:                 "object",
				Description:          "the fingerprints web_server_config_get returned, required for every write",
				AdditionalProperties: &jsonschema.Schema{Type: "string"},
			},
			"confirm": {
				Type:        "boolean",
				Description: "must be true: the call changes a live nginx configuration",
			},
		},
		Required:             []string{"server_name", "position", "new_context", "original_fingerprints"},
		AdditionalProperties: closedObject(),
	}
}

// newContextNodeSchema describes one node of the tree a new context builds.
func newContextNodeSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"enabled": {
				Type:        "boolean",
				Description: "whether the new context is enabled, an enabled context is written to the configuration",
			},
			"context_type": {
				Type:        "string",
				Description: "the nginx context type, for example location, server, upstream or directive",
			},
			"context_value": {
				Type:        "string",
				Description: "the value of the context, for example the location path or the directive text",
			},
			"children": {
				Type:        "array",
				Description: "the children of the new context, in configuration order",
				Items:       &jsonschema.Schema{Ref: "#/$defs/" + newContextDefinition},
			},
		},
		Required:             []string{"context_type"},
		AdditionalProperties: closedObject(),
	}
}

// closedObject is the "additionalProperties: false" of a closed object: the
// SDK derives it for every Go struct, and a hand written schema has to say it
// explicitly.
func closedObject() *jsonschema.Schema {
	return &jsonschema.Schema{Not: &jsonschema.Schema{}}
}
