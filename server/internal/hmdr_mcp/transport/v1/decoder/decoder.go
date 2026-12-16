// Package decoder converts the wire requests of the Heimdallr MCP transport
// layer into the domain requests the endpoint layer consumes.
//
// One constructor per tool returns the mcptransportv1.Decoder that adapts a
// wire request type to its service request type; the shared helpers below are
// the decoding primitives every domain decoder is built from.
package decoder

import (
	"context"

	"github.com/ClessLi/component-base/pkg/errors"
	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DecodeEmpty builds the decoder of a tool that takes no argument: the domain
// request is the constant handed in, whatever the wire request carries.
func DecodeEmpty[WireReq, DomainReq any](domain DomainReq) mcptransportv1.Decoder[WireReq, DomainReq] {
	return func(context.Context, WireReq) (DomainReq, error) {
		return domain, nil
	}
}

// DecodeResourceURI reads the URI of a resources/read request.
//
// The URI is the only information the SDK carries for a resource, so every
// resource decoder starts here.
func DecodeResourceURI(req *mcp.ReadResourceRequest) (string, error) {
	if req == nil || req.Params == nil || req.Params.URI == "" {
		return "", errors.New("the resource request carries no URI")
	}
	return req.Params.URI, nil
}

// DecodeResource builds the decoder of a resource: the domain request is the
// constant handed in, and the only validation is that the request still names
// its URI.
//
// The server routed the request by URI and the URI of a resource is fixed at
// registration, so a request that lost it is malformed, not misrouted.
func DecodeResource[DomainReq any](domain DomainReq) mcptransportv1.Decoder[*mcp.ReadResourceRequest, DomainReq] {
	return func(_ context.Context, req *mcp.ReadResourceRequest) (DomainReq, error) {
		if _, err := DecodeResourceURI(req); err != nil {
			return domain, err
		}
		return domain, nil
	}
}
