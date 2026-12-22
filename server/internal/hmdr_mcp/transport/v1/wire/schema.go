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
				Description: "the identifier of the group that owns the web server, required: read it with web_server_config_get_options\n\n中文：拥有该 Web 服务器的分组标识符，必填：通过 web_server_config_get_options 读取",
			},
			"host_id": {
				Type:        "integer",
				Description: "the identifier of the host that owns the web server, required: read it with web_server_config_get_options\n\n中文：拥有该 Web 服务器的主机标识符，必填：通过 web_server_config_get_options 读取",
			},
			"server_name": {
				Type:        "string",
				Description: "the nginx server name of the web server, as web_server_config_get_options lists it\n\n中文：Web 服务器的 nginx server 名称，与 web_server_config_get_options 列出的值一致",
			},
			"position": {
				Type:        "object",
				Description: "the position the new context is written at\n\n中文：新上下文写入的位置",
				Properties: map[string]*jsonschema.Schema{
					"config": {
						Type:        "string",
						Description: "the configuration file the context lives in, for example nginx.conf\n\n中文：上下文所在的配置文件，例如 nginx.conf",
					},
					"context_pos_path": {
						Type:        "array",
						Description: "the index of the context at each level of the file, empty for the file itself\n\n中文：上下文在文件各层级中的索引路径，空数组表示文件本身",
						Items:       &jsonschema.Schema{Type: "integer"},
					},
				},
				Required:             []string{"config", "context_pos_path"},
				AdditionalProperties: closedObject(),
			},
			"new_context": {
				Ref:         "#/$defs/" + newContextDefinition,
				Description: "the context that is written at the position\n\n中文：写入该位置的上下文",
			},
			"disable_the_target": {
				Type:        "boolean",
				Description: "whether the new context is disabled\n\n中文：新上下文是否处于禁用状态",
			},
			"original_fingerprints": {
				Type:                 "object",
				Description:          "the fingerprints web_server_config_get returned, required for every write\n\n中文：web_server_config_get 返回的指纹，每次写操作都必须提供",
				AdditionalProperties: &jsonschema.Schema{Type: "string"},
			},
			"confirm": {
				Type:        "boolean",
				Description: "must be true: the call changes a live nginx configuration\n\n中文：必须为 true：该调用会修改正在运行的 nginx 配置",
			},
		},
		Required:             []string{"group_id", "host_id", "server_name", "position", "new_context", "original_fingerprints"},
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
				Description: "whether the new context is enabled, an enabled context is written to the configuration\n\n中文：新上下文是否启用，启用的上下文会写入配置",
			},
			"context_type": {
				Type:        "string",
				Description: "the nginx context type, for example location, server, upstream or directive\n\n中文：nginx 上下文类型，例如 location、server、upstream 或 directive",
			},
			"context_value": {
				Type:        "string",
				Description: "the value of the context, for example the location path or the directive text\n\n中文：上下文的值，例如 location 路径或 directive 指令文本",
			},
			"children": {
				Type:        "array",
				Description: "the children of the new context, in configuration order\n\n中文：新上下文的子节点，按配置中的顺序排列",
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
