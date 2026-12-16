package probe

import (
	"container/list"
	"context"
	"math/rand"
	"sync"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"github.com/ClessLi/component-base/pkg/errors"
	"golang.org/x/sync/singleflight"
)

// CacheSettings configures the answer cache.
type CacheSettings struct {
	// Enabled switches the cache on or off. The probe gate stays active
	// either way, it is a separate protection of the probed services.
	Enabled bool

	// SuccessTTL is how long a completed probe is served, including the
	// "unreachable" conclusion of a probe that answered.
	SuccessTTL time.Duration

	// FailureTTL is how long a transport level failure is remembered.
	FailureTTL time.Duration

	// Jitter is the relative random spread applied to both lifetimes, in
	// [0, 1). It keeps the entries from expiring in lockstep.
	Jitter float64

	// MaxEntries is the capacity of the LRU and therefore the hard ceiling
	// of the memory the cache may use.
	MaxEntries int

	// IdentityIsolation keys the entries by the caller credential. With the
	// knob off all callers share one entry per proxied service.
	IdentityIsolation bool

	// InvalidateOnWrite drops the entries of a server whose configuration a
	// write tool changed.
	InvalidateOnWrite bool
}

// The documented defaults of the answer cache.
const (
	// DefaultCacheEnabled is the default of Enabled.
	DefaultCacheEnabled = true

	// DefaultSuccessTTL is the default lifetime of a completed probe.
	DefaultSuccessTTL = 30 * time.Second

	// DefaultFailureTTL is the default lifetime of a transport level failure.
	DefaultFailureTTL = 5 * time.Second

	// DefaultJitter is the default relative random spread of the lifetimes.
	DefaultJitter = 0.1

	// DefaultMaxEntries is the default LRU capacity of the cache.
	DefaultMaxEntries = 1024

	// DefaultIdentityIsolation is the default of IdentityIsolation.
	DefaultIdentityIsolation = true

	// DefaultInvalidateOnWrite is the default of InvalidateOnWrite.
	DefaultInvalidateOnWrite = true
)

// NewCacheSettings returns the documented defaults of the answer cache.
func NewCacheSettings() *CacheSettings {
	return &CacheSettings{
		Enabled:           DefaultCacheEnabled,
		SuccessTTL:        DefaultSuccessTTL,
		FailureTTL:        DefaultFailureTTL,
		Jitter:            DefaultJitter,
		MaxEntries:        DefaultMaxEntries,
		IdentityIsolation: DefaultIdentityIsolation,
		InvalidateOnWrite: DefaultInvalidateOnWrite,
	}
}

// cachedAnswer is one remembered answer.
//
// A failed answer is remembered as well when the failure happened before the
// backend answered: an unreachable backend would otherwise be dialled again by
// every call that arrives while it is down. The answer stops being served at
// freshTill and stops being tolerated at keepTill.
type cachedAnswer[T any] struct {
	key       Identity
	server    string
	value     T
	err       error
	checkedAt time.Time
	freshTill time.Time
	keepTill  time.Time
}

// flightOutcome is what a single flight hands back to the calls that waited
// for it.
type flightOutcome[T any] struct {
	value  T
	err    error
	origin Provenance
}

// Cache remembers probe answers and bounds the real probes.
//
// It exists because a repeated connectivity check of the same proxied service
// must not become a repeated probe: an upstream firewall reads that as a port
// scan. The probe gate is a second, independent protection that also stays
// active when the cache is switched off.
//
// The type parameter is the answer type of the caller, so the cache stays free
// of the Heimdallr API types; the store layer binds it to its own answer type.
// The server assembly builds one instance per process, so every caller shares
// the same answers and the same throttling state.
type Cache[T any] struct {
	settings CacheSettings
	clock    func() time.Time
	gate     *Gate

	mu      sync.Mutex
	recency *list.List
	index   map[Identity]*list.Element
	noise   *rand.Rand
	flights singleflight.Group
}

// NewCache builds the cache and the probe gate it drives.
//
// A nil cache configuration falls back to the documented defaults, and so does
// a nil gate.
func NewCache[T any](cache *CacheSettings, gate *Gate) *Cache[T] {
	now := time.Now
	if gate == nil {
		gate = newGate(nil, now)
	}
	return newCache[T](cache, gate, now)
}

// newCache builds the cache on the given clock, which the tests drive by hand.
func newCache[T any](cache *CacheSettings, gate *Gate, clock func() time.Time) *Cache[T] {
	if cache == nil {
		cache = NewCacheSettings()
	}
	if clock == nil {
		clock = time.Now
	}
	resolved := *cache
	if resolved.MaxEntries <= 0 {
		resolved.MaxEntries = DefaultMaxEntries
	}
	return &Cache[T]{
		settings: resolved,
		clock:    clock,
		gate:     gate,
		recency:  list.New(),
		index:    make(map[Identity]*list.Element),
		noise:    rand.New(rand.NewSource(clock().UnixNano())),
	}
}

// GetOrProbe answers a connectivity check, probing only when no usable answer
// is remembered.
//
// key identifies the answer, target identifies the probed service. The gate
// counts its interval per target, so two callers with distinct credentials
// still cannot turn one target into two probes.
func (c *Cache[T]) GetOrProbe(
	ctx context.Context, key, target Identity, probe func(context.Context) (T, error),
) (T, Provenance, error) {
	if c == nil {
		value, err := probe(ctx)
		return value, Provenance{CheckedAt: time.Now()}, err
	}
	if !c.settings.Enabled {
		value, err := c.probeOnce(ctx, target, probe)
		return value, Provenance{CheckedAt: c.now()}, err
	}

	if answer, ok := c.live(key); ok {
		return answer.value, Provenance{FromCache: true, CheckedAt: answer.checkedAt}, answer.err
	}

	var zero T
	shared, err, _ := c.flights.Do(key.Canonical(), func() (interface{}, error) {
		// Another flight may have filled the entry while this call waited
		// for its turn; serving it spares the target a second probe.
		if answer, ok := c.live(key); ok {
			return flightOutcome[T]{
				value:  answer.value,
				err:    answer.err,
				origin: Provenance{FromCache: true, CheckedAt: answer.checkedAt},
			}, nil
		}

		release, gateErr := c.gate.Acquire(target)
		if gateErr != nil {
			// The probe is not allowed right now. An expired answer that
			// is still inside its tolerance window is better than a
			// refusal: it is what the caller would have received a moment
			// earlier.
			if answer, ok := c.tolerated(key); ok {
				return flightOutcome[T]{
					value:  answer.value,
					err:    answer.err,
					origin: Provenance{FromCache: true, Stale: true, CheckedAt: answer.checkedAt},
				}, nil
			}
			return nil, gateErr
		}
		defer release()

		value, probeErr := probe(ctx)
		checkedAt := c.now()
		c.remember(key, value, probeErr, checkedAt)
		return flightOutcome[T]{value: value, err: probeErr, origin: Provenance{CheckedAt: checkedAt}}, nil
	})
	if err != nil {
		return zero, Provenance{}, err
	}

	outcome, ok := shared.(flightOutcome[T])
	if !ok {
		return zero, Provenance{},
			errors.New("the connectivity cache handed back an unexpected value")
	}
	return outcome.value, outcome.origin, outcome.err
}

// Invalidate drops every answer of one server after a write changed the
// configuration the answers were probed from.
func (c *Cache[T]) Invalidate(server string) {
	if c == nil || !c.settings.InvalidateOnWrite || server == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, element := range c.index {
		answer, ok := element.Value.(*cachedAnswer[T])
		if !ok || answer.server != server {
			continue
		}
		c.recency.Remove(element)
		delete(c.index, key)
	}
}

// entryCount reports how many answers are remembered, for the tests.
func (c *Cache[T]) entryCount() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.index)
}

// IsolatesByIdentity reports whether the entries are keyed by the caller
// credential.
func (c *Cache[T]) IsolatesByIdentity() bool {
	return c != nil && c.settings.IdentityIsolation
}

// probeOnce runs one probe behind the gate, without touching the cache.
func (c *Cache[T]) probeOnce(
	ctx context.Context, target Identity, probe func(context.Context) (T, error),
) (T, error) {
	var zero T
	release, err := c.gate.Acquire(target)
	if err != nil {
		return zero, err
	}
	defer release()
	return probe(ctx)
}

// live returns a fresh answer and refreshes its position in the LRU.
func (c *Cache[T]) live(key Identity) (*cachedAnswer[T], bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return nil, false
	}
	answer, ok := element.Value.(*cachedAnswer[T])
	if !ok || !now.Before(answer.freshTill) {
		// Expired answers are dropped lazily once their tolerance window
		// is over, so the map does not grow with answers nobody will ask
		// for again.
		if ok && now.After(answer.keepTill) {
			c.recency.Remove(element)
			delete(c.index, key)
		}
		return nil, false
	}
	c.recency.MoveToFront(element)
	return answer, true
}

// tolerated returns an expired answer that is still inside its tolerance
// window. It does not refresh the LRU position: a stale answer is not a hit.
func (c *Cache[T]) tolerated(key Identity) (*cachedAnswer[T], bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return nil, false
	}
	answer, ok := element.Value.(*cachedAnswer[T])
	if !ok || now.After(answer.keepTill) {
		return nil, false
	}
	return answer, true
}

// remember stores the outcome of a probe when remembering it is useful.
func (c *Cache[T]) remember(key Identity, value T, probeErr error, checkedAt time.Time) {
	ttl, worth := c.lifetime(probeErr)
	if !worth {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	answer := &cachedAnswer[T]{
		key:       key,
		server:    key.Server,
		value:     value,
		err:       probeErr,
		checkedAt: checkedAt,
		freshTill: checkedAt.Add(ttl),
		keepTill:  checkedAt.Add(2 * c.settings.SuccessTTL),
	}
	if element, ok := c.index[key]; ok {
		element.Value = answer
		c.recency.MoveToFront(element)
		return
	}
	c.index[key] = c.recency.PushFront(answer)

	for len(c.index) > c.settings.MaxEntries {
		victim := c.recency.Back()
		if victim == nil {
			break
		}
		c.recency.Remove(victim)
		if evicted, ok := victim.Value.(*cachedAnswer[T]); ok {
			delete(c.index, evicted.key)
		}
	}
}

// lifetime reports how long an answer may be served and whether it is worth
// remembering at all.
func (c *Cache[T]) lifetime(probeErr error) (time.Duration, bool) {
	if probeErr == nil {
		return c.spread(c.settings.SuccessTTL), true
	}
	// A failure of the credential or of the request is an answer about the
	// caller, not about the reachability of the probed service: remembering
	// it would deny the next caller a legitimate probe.
	switch {
	case code.IsCode(probeErr, code.ErrAuthTokenMissing),
		code.IsCode(probeErr, code.ErrAuthTokenInvalid),
		code.IsCode(probeErr, code.ErrAuthTokenExpired),
		code.IsCode(probeErr, code.ErrPermissionDenied),
		code.IsCode(probeErr, code.ErrInvalidArgument),
		code.IsCode(probeErr, code.ErrConfirmRequired),
		code.IsCode(probeErr, code.ErrProbeThrottled):
		return 0, false
	case code.IsCode(probeErr, code.ErrBackendUnavailable), IsTransportFailure(probeErr):
		return c.spread(c.settings.FailureTTL), true
	}
	return 0, false
}

// spread applies the configured relative noise to a lifetime, so the entries
// do not expire in lockstep after a backend restart.
func (c *Cache[T]) spread(base time.Duration) time.Duration {
	if c.settings.Jitter <= 0 {
		return base
	}
	factor := 1 + (c.noise.Float64()*2-1)*c.settings.Jitter
	if factor <= 0 {
		factor = 1
	}
	return time.Duration(float64(base) * factor)
}

// now reads the clock, tolerating a cache built without one.
func (c *Cache[T]) now() time.Time {
	if c == nil || c.clock == nil {
		return time.Now()
	}
	return c.clock()
}
