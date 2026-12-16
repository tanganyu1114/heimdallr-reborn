// Package wire declares the message shapes of the Heimdallr MCP transport
// layer.
//
// A wire type is what an MCP caller actually sees: the SDK infers the input
// schema of a tool from the Go type of its request and the output schema from
// the Go type of its answer, so the shapes are declared here, apart from the
// handler machinery that serves them.
//
// No credential is ever declared as a field of a wire type: it would show up in
// the schema the model reads and in the arguments the model writes. The
// credential travels in the request headers instead (see transport/v1/token.go).
package wire
