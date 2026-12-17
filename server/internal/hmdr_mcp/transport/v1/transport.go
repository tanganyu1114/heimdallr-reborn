// Package v1 is the transport layer of the Heimdallr MCP service.
//
// It adapts the endpoints to the SDK: one tool handler per tool, one resource
// handler per resource, one prompt handler per prompt. The Factory is the one
// seam between the transport and the handler subpackage: it hands out the
// endpoints the assemblers of the handler layer pair with their decoders and
// encoders.
//
// The wire types the SDK serializes live in the wire subpackage: the SDK
// derives the input schema of a tool from the Go type of its request, so the
// shapes the caller sees are declared there, apart from the handler machinery
// that reads them.
//
// A credential is never a field of a wire type. It would enter the schema the
// model reads and the arguments the model writes; it travels in the request
// headers instead, or is injected into the request context from the session
// credential the elicitation sign-in bound to the MCP session (see auth.go and
// token.go). The session credential lives only in process memory, associated
// with the MCP session that signed in.
package v1

import (
	epv1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/endpoint/v1"
)

// Factory hands the transport the endpoints every method is built on.
//
// The methods themselves are assembled by the handler layer from these
// endpoints (see definitions.go), so this contract names no tool: a tool is
// added to the declaration table of this package alone.
type Factory interface {
	Endpoints() epv1.EndpointsFactory
}

// transport is the Factory implementation.
type transport struct {
	endpoints epv1.EndpointsFactory
}

// Compile-time check that transport satisfies the factory contract.
var _ Factory = (*transport)(nil)

// NewFactory builds the transport layer on top of the endpoint layer.
func NewFactory(endpoints epv1.EndpointsFactory) Factory {
	return &transport{endpoints: endpoints}
}

// Endpoints returns the endpoint factory the methods are assembled from.
func (t *transport) Endpoints() epv1.EndpointsFactory {
	return t.endpoints
}
