package probe

import (
	"context"
	"io"
	"net"
	"net/url"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
)

// IsTransportFailure reports whether the failure happened before the backend
// answered at all: a dial failure, a timeout, a broken connection.
//
// The cache uses it to tell a transport level failure, which is worth
// remembering for the failure TTL, from an answer about the caller, which must
// never be remembered. The store error mapping uses it to pick the
// "unreachable" code of a failure that never reached the API server.
func IsTransportFailure(err error) bool {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

// retryableCause carries the retry delay of a rejected probe. It is the cause
// of the coded error the throttled failures return, which keeps the delay
// reachable through the error chain.
type retryableCause struct {
	retryAfter time.Duration
	reason     error
}

// Error implements error.
func (c *retryableCause) Error() string { return c.reason.Error() }

// Cause implements the causer contract of the component-base errors package.
func (c *retryableCause) Cause() error { return c.reason }

// Unwrap keeps the standard error chain working.
func (c *retryableCause) Unwrap() error { return c.reason }

// RetryAfter reports when the caller may probe again.
func (c *retryableCause) RetryAfter() time.Duration { return c.retryAfter }

// throttleReason is the fixed text of a rejected probe, published with the
// ErrProbeThrottled code.
const throttleReason = "the connectivity probe was rejected to protect the probed service"

// newThrottledError builds an ErrProbeThrottled failure carrying the retry
// delay.
//
// The coded error is the outer layer on purpose: code.IsCode only unwraps the
// coded type itself, so a container around it would hide the code from every
// caller that matches on it (the error encoder, the store error mapping and the
// cache decision about what may be remembered).
func newThrottledError(retryAfter time.Duration, format string, args ...interface{}) error {
	return code.WrapC(
		&retryableCause{retryAfter: retryAfter, reason: errors.Errorf(format, args...)},
		code.ErrProbeThrottled,
		throttleReason)
}

// newThrottledErrorWithoutDelay builds an ErrProbeThrottled failure that
// promises no retry delay.
//
// A rejection without a known delay must not carry one: a zero RetryAfter would
// reach the caller as a "retry-after: 0s" meta value and read as "ask again
// right away", which is exactly what the gate just refused.
func newThrottledErrorWithoutDelay(format string, args ...interface{}) error {
	return code.WrapC(
		errors.Errorf(format, args...),
		code.ErrProbeThrottled,
		throttleReason)
}
