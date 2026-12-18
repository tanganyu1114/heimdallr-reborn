package local

import (
	"strings"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
)

// mapSDKError turns a failure of the Heimdallr client SDK into one of the
// documented error codes of the service.
//
// The mapping lives with the implementation because the store is the only
// layer that sees the shape of an SDK failure: the sentinel of the pass
// through authentication, the wording the API server uses when it reports an
// authentication failure inside an HTTP 200 envelope, and the transport level
// failures that never reach the server at all.
func mapSDKError(err error) error {
	if err == nil {
		return nil
	}
	if isDocumentedCode(err) {
		return err
	}

	if errors.Is(err, mwauthv1.ErrCallerTokenMissing) {
		return code.WrapC(err, code.ErrAuthTokenMissing, "the request carries no Heimdallr sign-in")
	}
	if errors.Is(err, mwauthv1.ErrCallerTokenRejected) {
		return code.WrapC(err, code.ErrAuthTokenInvalid, tokenRejectedReason)
	}
	if probe.IsTransportFailure(err) {
		return code.WrapC(err, code.ErrBackendUnavailable, backendUnreachableReason)
	}

	// The API server reports authentication and authorization failures as a
	// message rather than a dedicated code, and a failing reverse proxy in
	// front of it answers with its own status line. The wording of the failure
	// is the only stable signal the SDK leaves in both cases.
	message := strings.ToLower(err.Error())
	switch {
	case containsMarker(message, authenticationMarkers):
		return code.WrapC(err, code.ErrAuthTokenInvalid, tokenRejectedReason)
	case containsMarker(message, authorizationMarkers):
		return code.WrapC(err, code.ErrPermissionDenied,
			"the caller is not allowed to perform this operation")
	case containsMarker(message, unavailabilityMarkers):
		return code.WrapC(err, code.ErrBackendUnavailable, backendUnreachableReason)
	}

	return code.WrapC(err, code.ErrBackendError,
		"the Heimdallr backend failed to answer the request, contact the administrator with the error details")
}

// tokenRejectedReason is the cause of a sign-in the backend refused.
const tokenRejectedReason = "the Heimdallr server rejected the signed-in credential; sign in again through the authorization page with an account or a personal API key and repeat the call"

// backendUnreachableReason is the cause of a backend that did not answer.
const backendUnreachableReason = "the Heimdallr backend could not be reached"

// isDocumentedCode reports whether the failure already carries one of the
// documented codes of the service, in which case it passes through untouched.
func isDocumentedCode(err error) bool {
	for _, known := range []int{
		code.ErrAuthTokenMissing,
		code.ErrAuthTokenInvalid,
		code.ErrAuthTokenExpired,
		code.ErrPermissionDenied,
		code.ErrInvalidArgument,
		code.ErrConfirmRequired,
		code.ErrBackendError,
		code.ErrBackendUnavailable,
		code.ErrProbeThrottled,
	} {
		if code.IsCode(err, known) {
			return true
		}
	}
	return false
}

// The message fragments of an absent, expired or rejected credential. The
// middleware of the API server answers "未登录或非法访问"; the token parser
// answers with the jwt-go failures.
var authenticationMarkers = []string{
	"unauthorized",
	"token is expired",
	"token expired",
	"invalid token",
	"that's not even a token",
	"token not active yet",
	"couldn't handle this token",
	"status: 401",
	"未登录",
	"令牌失效",
}

// The message fragments of a denied operation.
var authorizationMarkers = []string{
	"forbidden",
	"permission denied",
	"status: 403",
	"权限不足",
	"无权限",
}

// The message fragments of a backend that answered but could not serve the
// request.
var unavailabilityMarkers = []string{
	"status: 500",
	"status: 502",
	"status: 503",
	"status: 504",
	"connection refused",
	"no such host",
	"connection reset by peer",
}

// containsMarker reports whether the lower cased message contains one of the
// markers.
func containsMarker(message string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(message, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}
