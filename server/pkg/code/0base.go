package code

// The shared error codes of the Heimdallr project. The comment of every constant is
// parsed by the generator of the framework, its shape is
// `// ErrName - <HTTP status>: <user facing message>.` and it is what a caller reads
// back through the plain error text and, for the MCP server, through _meta.error-code.
//
// The Heimdallr API server and the CLI do not consume structured error codes yet, so
// this section keeps nothing but one placeholder. It has to stay for two reasons:
//
//	the generator aborts on an empty constant set, so a placeholder is the minimum
//	that keeps `go generate ./pkg/code/` working;
//
//	code 0 is reserved by errors.Register, so the placeholder has to start at 1.
//
// Do not return ErrReserved to a caller: it exists to keep the code space and the
// generator alive, not to describe a failure.

// Base errors of the whole Heimdallr project.
// Code must start with 1.
// Service ID: 00, Module ID: 00
const (
	// ErrReserved - 500: Reserved placeholder of the Heimdallr code space, it is never returned to a caller.
	ErrReserved int = iota + 1
)
