package v1

import (
	"context"
	"time"

	mcpcontrolv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/control/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
)

// NewResultMetaEnhancer publishes the provenance of a tool answer in the _meta
// of the result.
//
// Every successful answer names the server that produced it; the answer of a
// connectivity check also says whether it came from the cache, whether it is
// stale and when the probe it rests on was actually run. A model that reads
// cached=true knows the answer may be up to one success TTL old, which is the
// difference between "the upstream is down" and "the upstream was down".
func NewResultMetaEnhancer(serverName string) mcpcontrolv1.ResultMetaEnhancer {
	return func(ctx context.Context, _ *mcp.CallToolRequest, result *mcp.CallToolResult) *mcp.CallToolResult {
		if result == nil {
			return result
		}
		if result.Meta == nil {
			result.Meta = make(mcp.Meta, 4)
		}
		result.Meta[mcpapiv1.MetaKeyServer] = serverName

		holder := mcpapiv1.MetaHolderFromContext(ctx)
		if holder == nil {
			return result
		}
		cached, stale, checkedAt := holder.Snapshot()
		if checkedAt.IsZero() {
			// The tool never touched the connectivity cache, so there is no
			// provenance to publish.
			return result
		}
		result.Meta[mcpapiv1.MetaKeyCached] = cached
		result.Meta[mcpapiv1.MetaKeyStale] = stale
		result.Meta[mcpapiv1.MetaKeyCheckedAt] = checkedAt.UTC().Format(time.RFC3339)
		return result
	}
}
