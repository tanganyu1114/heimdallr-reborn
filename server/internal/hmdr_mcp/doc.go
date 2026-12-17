// Package hmdrmcp is the Heimdallr MCP service.
//
// It is the business side of the generic MCP server of component-base: the
// hooks assemble the five layer pipeline, the transport layer declares the
// methods and this package turns the parsed configuration into a running
// server. The JSON-RPC handling, the initialize handshake, capability
// negotiation, session lifecycle and the Streamable HTTP transport belong to
// the framework and the MCP SDK, never to this package.
//
// The layers, from the wire inward:
//
//	transport/v1 - the wire types, tool/resource/prompt handlers, the token
//	               enricher and guard, the tool error encoder and the result
//	               meta enhancer. It decodes into a domain request and encodes
//	               a domain response back, nothing else.
//	endpoint/v1  - pure forwarding from a domain request to the service.
//	service/v1   - argument validation, the confirmation gate, the caller
//	               credential requirement and the mapping of SDK errors onto
//	               the codes of server/pkg/code.
//	store/v1     - the only layer that talks to the Heimdallr backend, always
//	               through the client SDK, never through the database or a bare
//	               HTTP call. It borrows the connectivity cache of the probe
//	               package and drops its entries after a write.
//	middleware/v1- the method middlewares, registered under a name and enabled
//	               by the middlewares list of the run options.
//
// No package below internal/hmdr_mcp imports this one, so the wiring in
// hooks.go, server.go and config is the single place where the layers meet.
//
// One invariant deserves repeating at the package level: the caller credential
// is never part of a tool input, never written to disk and never written to a
// log line. Every request rebuilds the SDK client with the credential of that
// request, because the SDK binds its context at construction time; reusing a
// client would leak one caller's identity into another caller's call. When the
// elicitation sign-in is enabled, the only credential state the process keeps
// is the in-memory association between an MCP session and the token the user
// obtained through the authorization page; account passwords and verification
// answers never reach the process.
package hmdrmcp
