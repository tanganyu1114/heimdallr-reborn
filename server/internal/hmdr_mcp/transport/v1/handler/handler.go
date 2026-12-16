// Package handler builds the SDK handlers of the Heimdallr MCP transport
// layer from the endpoint, decoder and encoder of every domain.
//
// The package holds two things: the assemblers, one per tool, resource and
// prompt (see tools.go, resources.go and prompts.go), and the adapter that
// pairs an endpoint with a decoder and an encoder into a typed SDK handler.
// The transport names the assemblers in its declaration table, so the shape of
// a method is declared once, where its schema is derived from the very types
// the handler reads.
package handler

import (
	"context"

	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	mcpep "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/endpoint/v1"
	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewTool adapts one endpoint to an SDK typed tool handler.
//
// The answer of the encoder is normalized before the SDK serializes it: a nil
// collection of the wire type would become JSON null, which the output schema
// of the same tool forbids (see wire.WithoutNullCollections).
func NewTool[WireReq, DomainReq, DomainResp, WireResp any](
	endpoint epv1.Endpoint[DomainReq, DomainResp],
	decoder mcptransportv1.Decoder[WireReq, DomainReq],
	encoder mcptransportv1.Encoder[DomainResp, WireResp],
) mcp.ToolHandlerFor[WireReq, WireResp] {
	// The service endpoint is an alias of the framework endpoint; naming the
	// framework type explicitly keeps tooling on the identical type.
	ep := mcpep.Endpoint[DomainReq, DomainResp](endpoint)
	return mcptransportv1.NewToolHandler[WireReq, DomainReq, DomainResp, WireResp](
		ep, decoder, normalizedEncoder(encoder))
}

// normalizedEncoder wraps an encoder so its answer never carries a nil slice
// or a nil map.
func normalizedEncoder[DomainResp, WireResp any](
	encoder mcptransportv1.Encoder[DomainResp, WireResp],
) mcptransportv1.Encoder[DomainResp, WireResp] {
	return func(ctx context.Context, resp DomainResp) (WireResp, error) {
		wireResp, err := encoder(ctx, resp)
		if err != nil {
			return wireResp, err
		}
		return wirev1.WithoutNullCollections(wireResp), nil
	}
}

// NewResource adapts one endpoint to an SDK resource handler.
func NewResource[DomainReq, DomainResp any](
	endpoint epv1.Endpoint[DomainReq, DomainResp],
	decoder mcptransportv1.Decoder[*mcp.ReadResourceRequest, DomainReq],
	encoder mcptransportv1.Encoder[DomainResp, *mcp.ReadResourceResult],
) mcp.ResourceHandler {
	ep := mcpep.Endpoint[DomainReq, DomainResp](endpoint)
	return mcptransportv1.NewResourceHandler[DomainReq, DomainResp](ep, decoder, encoder)
}
