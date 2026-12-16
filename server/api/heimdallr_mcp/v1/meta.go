// Package v1 defines the contract the Heimdallr MCP surface shares between its
// layers.
//
// It is the MCP counterpart of the heimdallr_api/v1 package: MetaHolder is the
// carrier the store fills with the provenance of a connectivity answer and the
// transport publishes in the result metadata, the MetaKey constants fix the
// names of that metadata, the types in tools.go fix the shape the layers pass
// between them and the constants in method_names.go fix the names of the
// methods, so the layers cannot drift apart. The wire shape and the schema of a
// tool are owned by the transport/v1/wire package, which is what a client sees.
// The package holds no behaviour beyond the contract: it depends only on the
// standard library and on the public contract packages its types name.
package v1

import (
	"context"
	"sync"
	"time"
)

// The result metadata keys of a tool answer. They are the wire contract of the
// MCP surface: the transport publishes them and a client reads them.
const (
	// MetaKeyServer names the server that produced the answer.
	MetaKeyServer = "server"

	// MetaKeyCached reports whether the answer came from the connectivity
	// cache instead of a fresh probe.
	MetaKeyCached = "cached"

	// MetaKeyStale reports whether the cached answer is stale: it is served
	// past its freshness window, inside its tolerance window, because the
	// probe gate refused a new probe.
	MetaKeyStale = "stale"

	// MetaKeyCheckedAt is the RFC3339 time the probe the answer rests on was
	// actually run.
	MetaKeyCheckedAt = "checked-at"
)

// The error metadata keys of a failed tool answer. They are the wire contract
// of the failure surface of the MCP surface: the transport encodes them and a
// client reads them to decide whether the failure is worth repeating.
const (
	// MetaKeyErrorCode is the numeric code of the failure.
	MetaKeyErrorCode = "error-code"

	// MetaKeyErrorNamespace names the code space the code belongs to.
	MetaKeyErrorNamespace = "error-namespace"

	// MetaKeyErrorReference points at the document that describes the code.
	MetaKeyErrorReference = "error-reference"

	// MetaKeyRetryable reports whether repeating the call may succeed.
	MetaKeyRetryable = "retryable"

	// MetaKeyRetryAfter is the delay to wait before repeating the call. It is
	// published only when the failure carries one.
	MetaKeyRetryAfter = "retry-after"
)

// MetaHolder carries the provenance of a connectivity answer from the store
// layer up to the result metadata enhancer of the transport layer.
//
// It lives here because the store writes it and the transport reads it; a
// holder owned by the transport would reverse the dependency between the two
// layers. The transport installs one holder into the context of every
// tools/call request, the store fills it when it serves an answer and the
// enhancer publishes it in the _meta of the result.
type MetaHolder struct {
	mu        sync.Mutex
	cached    bool
	stale     bool
	checkedAt time.Time
}

// NewMetaHolder returns an empty holder.
func NewMetaHolder() *MetaHolder {
	return &MetaHolder{}
}

// Set records how the answer was produced. A nil holder ignores the call.
func (h *MetaHolder) Set(cached, stale bool, checkedAt time.Time) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cached = cached
	h.stale = stale
	h.checkedAt = checkedAt
}

// Snapshot reads how the answer was produced.
func (h *MetaHolder) Snapshot() (cached, stale bool, checkedAt time.Time) {
	if h == nil {
		return false, false, time.Time{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cached, h.stale, h.checkedAt
}

// holderKey is the private context key of the holder.
type holderKey struct{}

// WithMetaHolder returns a context carrying the holder. A nil holder leaves the
// context untouched.
func WithMetaHolder(ctx context.Context, holder *MetaHolder) context.Context {
	if holder == nil {
		return ctx
	}
	return context.WithValue(ctx, holderKey{}, holder)
}

// MetaHolderFromContext returns the holder carried by the context, or nil when
// the context carries none.
func MetaHolderFromContext(ctx context.Context) *MetaHolder {
	if ctx == nil {
		return nil
	}
	holder, _ := ctx.Value(holderKey{}).(*MetaHolder)
	return holder
}
