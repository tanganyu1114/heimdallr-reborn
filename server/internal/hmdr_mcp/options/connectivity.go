package options

import (
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"

	"github.com/ClessLi/component-base/pkg/errors"
)

// ConnectivityOptions configures the connectivity check protections: the
// result cache and the probe gate.
//
// Both protections exist for one reason: repeating the connectivity check of
// the same proxied service must not turn into repeated probes, which a backend
// or an upstream firewall can read as a port scan. Their switches are
// independent: Enabled turns the cache off, while the probe gate stays active
// either way.
type ConnectivityOptions struct {
	// Enabled turns the answer cache on. The probe gate stays active when
	// the cache is off; the two protections are independent.
	Enabled bool `json:"enabled" mapstructure:"enabled"`

	// SuccessTTL is the lifetime of a completed probe, including the
	// "unreachable" conclusion delivered by a reachable API server:
	// probing again does not change that answer within this window.
	SuccessTTL time.Duration `json:"success-ttl" mapstructure:"success-ttl"`

	// FailureTTL is the lifetime of a transport level failure (dial error,
	// timeout, 5xx): the backend is unhealthy, so the identical probe must
	// not be repeated right away.
	FailureTTL time.Duration `json:"failure-ttl" mapstructure:"failure-ttl"`

	// Jitter is the relative random spread added to both lifetimes, in
	// [0, 1). It keeps the entries from expiring in lockstep after a
	// backend restart.
	Jitter float64 `json:"jitter" mapstructure:"jitter"`

	// MaxEntries is the LRU capacity of the cache.
	MaxEntries int `json:"max-entries" mapstructure:"max-entries"`

	// IdentityIsolation keys the entries by the caller credential. Turning
	// it off shares one entry between all callers, which is faster but
	// reveals the probe result of one caller to another.
	IdentityIsolation bool `json:"identity-isolation" mapstructure:"identity-isolation"`

	// InvalidateOnWrite drops the entries of a server whose configuration a
	// write tool changed.
	InvalidateOnWrite bool `json:"invalidate-on-write" mapstructure:"invalidate-on-write"`

	// MinInterval is the minimum interval between two real probes of the
	// same target, counted across callers.
	MinInterval time.Duration `json:"min-interval" mapstructure:"min-interval"`

	// MaxConcurrent bounds the probes running at the same time across all
	// callers. Zero means unbounded.
	MaxConcurrent int `json:"max-concurrent" mapstructure:"max-concurrent"`
}

// NewConnectivityOptions returns ConnectivityOptions with the documented
// defaults.
func NewConnectivityOptions() *ConnectivityOptions {
	return &ConnectivityOptions{
		Enabled:           probe.DefaultCacheEnabled,
		SuccessTTL:        probe.DefaultSuccessTTL,
		FailureTTL:        probe.DefaultFailureTTL,
		Jitter:            probe.DefaultJitter,
		MaxEntries:        probe.DefaultMaxEntries,
		IdentityIsolation: probe.DefaultIdentityIsolation,
		InvalidateOnWrite: probe.DefaultInvalidateOnWrite,
		MinInterval:       probe.DefaultMinInterval,
		MaxConcurrent:     probe.DefaultMaxConcurrent,
	}
}

// Validate reports the invalid connectivity options.
func (o *ConnectivityOptions) Validate() []error {
	errs := make([]error, 0, 7)

	if o.SuccessTTL <= 0 {
		errs = append(errs, errors.Errorf(
			"--connectivity.success-ttl %v: must be greater than 0", o.SuccessTTL))
	}
	if o.FailureTTL <= 0 {
		errs = append(errs, errors.Errorf(
			"--connectivity.failure-ttl %v: must be greater than 0", o.FailureTTL))
	}
	if o.FailureTTL > 0 && o.SuccessTTL > 0 && o.FailureTTL > o.SuccessTTL {
		errs = append(errs, errors.Errorf(
			"--connectivity.failure-ttl %v: must not exceed --connectivity.success-ttl %v",
			o.FailureTTL, o.SuccessTTL))
	}
	if o.Jitter < 0 || o.Jitter >= 1 {
		errs = append(errs, errors.Errorf(
			"--connectivity.jitter %v: must be in [0, 1)", o.Jitter))
	}
	if o.MaxEntries <= 0 {
		errs = append(errs, errors.Errorf(
			"--connectivity.max-entries %d: must be greater than 0", o.MaxEntries))
	}
	if o.MinInterval < 0 {
		errs = append(errs, errors.Errorf(
			"--connectivity.min-interval %v: must be greater than or equal to 0", o.MinInterval))
	}
	if o.MaxConcurrent < 0 {
		errs = append(errs, errors.Errorf(
			"--connectivity.max-concurrent %d: must be greater than or equal to 0", o.MaxConcurrent))
	}

	return errs
}

// Complete fills in the defaults that depend on the other options and hands
// back the completed section.
func (o *ConnectivityOptions) Complete() *CompletedConnectivityOptions {
	if o == nil {
		return NewConnectivityOptions().Complete()
	}
	if o.SuccessTTL == 0 {
		o.SuccessTTL = probe.DefaultSuccessTTL
	}
	if o.FailureTTL == 0 {
		o.FailureTTL = probe.DefaultFailureTTL
	}
	if o.MaxEntries == 0 {
		o.MaxEntries = probe.DefaultMaxEntries
	}
	return &CompletedConnectivityOptions{ConnectivityOptions: o}
}

// CompletedConnectivityOptions is a ConnectivityOptions with every default
// applied.
type CompletedConnectivityOptions struct {
	*ConnectivityOptions
}
