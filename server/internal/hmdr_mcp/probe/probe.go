// Package probe bounds the real connectivity probes of the service.
//
// A repeated connectivity check of the same proxied service must not become a
// repeated probe: an upstream firewall reads that as a port scan. The package
// keeps the pieces that prevent it, and keeps them free of the Heimdallr API
// types so a test can drive them without a backend:
//
//   - Cache remembers the answers of the probes in a bounded LRU and reports
//     the provenance of every answer it hands back.
//   - Gate is the second, independent protection: a minimum interval between
//     two probes of one target, counted across callers, and a ceiling on the
//     probes running at the same time. It stays active when the cache is off.
//   - Identity is the key of one answer, strong enough that two distinct
//     answers never share an entry.
//
// The store layer binds the cache to the answer type it hands back and runs
// the real probe (see store/v1/local).
package probe

import "time"

// Provenance explains how an answer was produced.
//
// The store copies it into the MetaHolder of the request context, from where
// the transport layer publishes it in the _meta block of the tool result.
type Provenance struct {
	// FromCache reports that the answer was not probed for this call.
	FromCache bool

	// Stale reports that the answer is expired and was served only because
	// the gate refused a fresh probe.
	Stale bool

	// CheckedAt is the moment of the probe that produced the answer.
	CheckedAt time.Time
}
