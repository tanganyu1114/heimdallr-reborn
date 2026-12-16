// Package code defines the error codes of the Heimdallr project.
//
// The codes follow the number layout of github.com/ClessLi/component-base/pkg/errors:
//
//	SS   - Service ID, the leading digits of the 6 digit number, one per sub project
//	MM   - Module ID, the two digits in the middle
//	NNNN - Sequence inside the module
//
// A number therefore decomposes as `service*10000 + module*100 + sequence`: 140104 is
// the fourth code of module 01 of service 14.
//
// Service ID layout:
//
//	00 - Heimdallr shared codes, no sub project owns them (still placeholders only)
//	14 - the Heimdallr MCP server, the first sub project to adopt structured codes
//
// Service IDs 10 to 12 are used by the reference project of the framework, they stay
// unused here so a future sub project can claim a number without a collision.
//
// Module layout of service ID 14:
//
//	00 - base errors every call path may produce
//	01 - authentication and authorization of the caller credential
//	02 - the tool pipeline: argument validation and the confirmation gate
//	03 - the result cache and the probe budget
//	04 - the Heimdallr backend clients
//
// Only the numbered source files (0base.go, 14mcp.go) are written by hand.
// code_generated.go and errors_generated.go are produced by the code generator of
// the framework and must never be edited:
//
//	go generate ./pkg/code/
//
// The generator reads the HTTP status and the user facing message out of the comment
// of every constant, so the comment format `// ErrXxx - <status>: <Message>.` is part
// of the contract of this package.
//
// Allowed HTTP status codes:
//
//	StatusOK                  = 200 // RFC 7231, 6.3.1
//	StatusBadRequest          = 400 // RFC 7231, 6.5.1
//	StatusUnauthorized        = 401 // RFC 7235, 3.1
//	StatusForbidden           = 403 // RFC 7231, 6.5.3
//	StatusRequestTimeout      = 408 // RFC 7231, 6.5.7
//	StatusTooManyRequests     = 429 // RFC 6585, 4
//	StatusInternalServerError = 500 // RFC 7231, 6.6.1
//	StatusServiceUnavailable  = 503 // RFC 7231, 6.6.4
//
// A code whose status is 408, 429 or 503 is the retryable set: repeating the same
// call can succeed once the upstream recovers or its window rolls out. Any other
// status means the caller has to change something before it retries.
//
// Usage:
//
//	err := code.WithCode(code.ErrInvalidArgument, "the tool %q does not accept %q", name, key)
//	err = code.WrapC(cause, code.ErrBackendUnavailable, "Heimdallr could not be reached")
//	if code.IsCode(err, code.ErrProbeThrottled) { ... }
//	coder := errors.ParseCoder(err) // HTTP status, user message, reference of the code
package code // import "github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

//go:generate go run github.com/ClessLi/component-base/tools/codegen -type=int -fullname=Heimdallr -namespace=Heimdallr -doc-output=../../../docs/guide/zh-CN/api/error_code_generated.md -wrapper
