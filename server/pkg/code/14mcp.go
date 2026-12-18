package code

// The error codes of the Heimdallr MCP server, the sub project with service ID 14.
// They live in this package and not in their own one because they belong to the same
// code space as the shared codes of the project: one namespace "Heimdallr", one
// generated list, one registration table.
//
// The names carry the meaning of the retired string codes of the first iteration:
// AUTH_TOKEN_MISSING is ErrAuthTokenMissing, TOOL_NOT_ENABLED has no successor
// because a disabled tool is simply not registered any more and the SDK answers an
// unknown tool call with a protocol error.
//
// Renumbering note: ErrPermissionDenied used to be 140105 next to the retired
// ErrAuthServiceAccountFailed. The service account model is gone with the pure token
// pass through, so the gap is closed and the code is 140104 now. Nothing ever
// consumed the old number, the whole package had no caller before the MCP server.

// Base errors of every call path.
// Code must start with 140001.
// Service ID: 14, Module ID: 00
const (
	// ErrUnknown - 500: Contact the Heimdallr administrator with the error details for investigation.
	ErrUnknown int = iota + 140001
)

// Authentication and authorization of the caller sign-in.
// Code must start with 140101.
// Service ID: 14, Module ID: 01
const (
	// ErrAuthTokenMissing - 401: Sign in to Heimdallr through the authorization page with an account or a personal API key, then repeat the request.
	ErrAuthTokenMissing int = iota + 140101

	// ErrAuthTokenInvalid - 401: Sign in again through the authorization page with an account or a personal API key, then repeat the request.
	ErrAuthTokenInvalid

	// ErrAuthTokenExpired - 401: Renew the Heimdallr sign-in through the authorization page with an account or a personal API key, then repeat the request.
	ErrAuthTokenExpired

	// ErrPermissionDenied - 403: Ask the Heimdallr administrator to grant the Casbin policy of that operation to the caller.
	ErrPermissionDenied

	// ErrAuthRequired - 401: Complete the Heimdallr sign-in through the authorization page with an account or a personal API key, then repeat the tool call.
	ErrAuthRequired
)

// The tool pipeline: argument validation and the confirmation gate.
// Code must start with 140201.
// Service ID: 14, Module ID: 02
const (
	// ErrInvalidArgument - 400: Check the tool arguments against the input schema of the tool and repeat the call.
	ErrInvalidArgument int = iota + 140201

	// ErrConfirmRequired - 400: Repeat the call with the confirm argument set to true to accept the state change.
	ErrConfirmRequired
)

// The result cache and the probe budget.
// Code must start with 140301.
// Service ID: 14, Module ID: 03
const (
	// ErrProbeThrottled - 429: Retry the connectivity check at or after the retry-after instant of the answer.
	ErrProbeThrottled int = iota + 140301
)

// The Heimdallr backend clients.
// Code must start with 140401.
// Service ID: 14, Module ID: 04
const (
	// ErrBackendError - 500: Contact the Heimdallr administrator with the error details for investigation.
	ErrBackendError int = iota + 140401

	// ErrBackendUnavailable - 503: Retry the call after the Heimdallr backend becomes reachable again.
	ErrBackendUnavailable
)
