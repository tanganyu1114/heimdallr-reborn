// Package encoder converts the domain answers of the Heimdallr MCP transport
// layer into the wire answers the SDK serializes for the caller.
//
// One constructor per tool returns the mcptransportv1.Encoder that adapts a
// service response type to its wire response type; the shared helpers below
// are the encoding primitives every domain encoder is built from.
package encoder

import (
	"context"
	"encoding/json"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	"github.com/ClessLi/component-base/pkg/errors"
	mcptransportv1 "github.com/ClessLi/component-base/pkg/generic_server/framework/mcp/transport/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewTextLinesEncoder encodes the answer of the tools that read configuration
// text.
func NewTextLinesEncoder() mcptransportv1.Encoder[mcpapiv1.TextLinesResp, wirev1.TextLinesResponse] {
	return func(_ context.Context, resp mcpapiv1.TextLinesResp) (wirev1.TextLinesResponse, error) {
		return wirev1.TextLinesResponse{Lines: resp.Lines}, nil
	}
}

// NewWriteResponseEncoder encodes the answer of every configuration write.
//
// The message is a fixed next step: a write that succeeded still leaves the
// caller responsible for reading the configuration back, and the sentence says
// so instead of leaving a bare boolean.
func NewWriteResponseEncoder() mcptransportv1.Encoder[mcpapiv1.WriteResp, wirev1.WriteResponse] {
	return func(_ context.Context, resp mcpapiv1.WriteResp) (wirev1.WriteResponse, error) {
		return wirev1.WriteResponse{
			ServerName: resp.ServerName,
			Operation:  resp.Operation,
			Succeeded:  resp.Succeeded,
			Message:    "the configuration change was applied, read the configuration again to confirm it",
		}, nil
	}
}

// EncodeJSONResource renders a domain answer as one JSON resource content.
//
// A resource answer has no _meta channel and no structured output, so the
// whole answer becomes the text of a single content. The payload is the wire
// form of the answer, the same fields the matching tool returns: a client that
// reads the resource sees the names the tool schema documents.
func EncodeJSONResource[DomainResp, WireResp any](
	uri string, convert func(DomainResp) WireResp,
) mcptransportv1.Encoder[DomainResp, *mcp.ReadResourceResult] {
	return func(_ context.Context, resp DomainResp) (*mcp.ReadResourceResult, error) {
		payload, err := json.Marshal(wirev1.WithoutNullCollections(convert(resp)))
		if err != nil {
			return nil, errors.Wrap(err, "failed to marshal the resource content")
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      uri,
				MIMEType: "application/json",
				Text:     string(payload),
			}},
		}, nil
	}
}
