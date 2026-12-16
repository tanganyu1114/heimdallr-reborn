package probe

import (
	"sync"
	"time"
)

// GateSettings configures the probe gate.
type GateSettings struct {
	// MinInterval is the smallest interval between two real probes of one
	// target, counted across callers. Zero disables the interval, not the
	// gate: the concurrency ceiling stays active.
	MinInterval time.Duration

	// MaxConcurrent bounds the probes running at the same time. Zero means
	// unbounded.
	MaxConcurrent int
}

// The documented defaults of the probe gate.
const (
	// DefaultMinInterval is the default interval between two probes of one
	// target.
	DefaultMinInterval = 5 * time.Second

	// DefaultMaxConcurrent is the default ceiling of concurrent probes.
	DefaultMaxConcurrent = 4
)

// NewGateSettings returns the documented defaults of the probe gate.
func NewGateSettings() *GateSettings {
	return &GateSettings{
		MinInterval:   DefaultMinInterval,
		MaxConcurrent: DefaultMaxConcurrent,
	}
}

// Gate bounds the real probes.
//
// Both protections share one gate because they protect the same thing, the
// upstream services: a minimum interval between two probes of the same target,
// counted across callers, and a ceiling on the probes running at the same
// time.
type Gate struct {
	interval time.Duration
	slots    chan struct{}
	clock    func() time.Time

	mu        sync.Mutex
	lastProbe map[Identity]time.Time
}

// NewGate builds the gate from its configuration; nil falls back to the
// documented defaults.
func NewGate(cfg *GateSettings) *Gate {
	return newGate(cfg, time.Now)
}

// newGate builds the gate on the given clock, which the tests drive by hand.
func newGate(cfg *GateSettings, clock func() time.Time) *Gate {
	if cfg == nil {
		cfg = NewGateSettings()
	}
	resolved := *cfg
	if resolved.MinInterval < 0 {
		resolved.MinInterval = 0
	}
	if resolved.MaxConcurrent < 0 {
		resolved.MaxConcurrent = 0
	}
	if clock == nil {
		clock = time.Now
	}
	gate := &Gate{
		interval:  resolved.MinInterval,
		clock:     clock,
		lastProbe: make(map[Identity]time.Time),
	}
	if resolved.MaxConcurrent > 0 {
		gate.slots = make(chan struct{}, resolved.MaxConcurrent)
	}
	return gate
}

// Acquire reserves one probe of the target and returns the function that
// releases it once the probe is over. A refused probe comes back as
// ErrProbeThrottled carrying the delay after which the caller may ask again.
func (g *Gate) Acquire(target Identity) (func(), error) {
	if g == nil {
		return func() {}, nil
	}

	moment := g.clock()
	g.mu.Lock()
	if g.interval > 0 {
		if last, seen := g.lastProbe[target]; seen {
			if waited := moment.Sub(last); waited < g.interval {
				delay := g.interval - waited
				g.mu.Unlock()
				return nil, newThrottledError(delay,
					"the connectivity probe of %s was rejected to protect the target, retry in %s",
					target, delay.Round(time.Millisecond))
			}
		}
	}
	if g.slots != nil {
		select {
		case g.slots <- struct{}{}:
		default:
			g.mu.Unlock()
			// Without a minimum interval there is no delay to promise:
			// the caller succeeds as soon as a running probe finishes.
			if g.interval <= 0 {
				return nil, newThrottledErrorWithoutDelay(
					"too many connectivity probes are running at the same time, retry once a running probe finished")
			}
			return nil, newThrottledError(g.interval,
				"too many connectivity probes are running at the same time, retry in %s",
				g.interval.Round(time.Millisecond))
		}
	}
	// The interval is counted from the start of the probe: a probe that
	// fails protects the target just like a probe that succeeds.
	g.lastProbe[target] = moment
	g.forget(moment)
	g.mu.Unlock()

	var released sync.Once
	return func() {
		released.Do(func() {
			if g.slots != nil {
				<-g.slots
			}
		})
	}, nil
}

// forget drops targets nobody probed for a while, so the bookkeeping does not
// grow with every distinct configuration ever probed.
func (g *Gate) forget(now time.Time) {
	const maxTracked = 1024
	if len(g.lastProbe) <= maxTracked {
		return
	}
	horizon := g.interval * 4
	if horizon <= 0 {
		horizon = time.Minute
	}
	for target, last := range g.lastProbe {
		if now.Sub(last) > horizon {
			delete(g.lastProbe, target)
		}
	}
}
