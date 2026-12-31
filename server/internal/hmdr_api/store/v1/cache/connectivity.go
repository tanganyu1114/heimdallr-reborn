package cache

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	metav1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The documented defaults of the connectivity answer cache. They match the
// defaults of the probe cache of the MCP server, so both layers age the
// answers of one proxied service alike.
const (
	// DefaultConnectivityEnabled is the default of Enabled.
	DefaultConnectivityEnabled = true

	// DefaultConnectivitySuccessTTL is the default lifetime of a completed
	// connectivity check.
	DefaultConnectivitySuccessTTL = 30 * time.Second

	// DefaultConnectivityFailureTTL is the default lifetime of a transport
	// level failure of the backend.
	DefaultConnectivityFailureTTL = 5 * time.Second

	// DefaultConnectivityJitter is the default relative random spread of the
	// lifetimes.
	DefaultConnectivityJitter = 0.1

	// DefaultConnectivityStaleTolerance is the default window in which an
	// expired answer may still be served when the gate refuses a fresh probe.
	DefaultConnectivityStaleTolerance = 2 * DefaultConnectivitySuccessTTL

	// DefaultConnectivityMinInterval is the default interval between two real
	// probes of one proxied service.
	DefaultConnectivityMinInterval = 5 * time.Second

	// DefaultConnectivityMaxConcurrency is the default ceiling of probes
	// running at the same time.
	DefaultConnectivityMaxConcurrency = 4

	// DefaultConnectivitySweepInterval is the default interval of the hot
	// entry sweep.
	DefaultConnectivitySweepInterval = 30 * time.Second

	// DefaultConnectivityHotWindow is the default window after which an entry
	// that nobody asked for is no longer kept fresh in the background.
	DefaultConnectivityHotWindow = 5 * time.Minute

	// DefaultConnectivityMaxRefreshPerTick is the default number of entries
	// one sweep may refresh.
	DefaultConnectivityMaxRefreshPerTick = 32

	// DefaultConnectivityMaxEntries is the default LRU capacity of the cache.
	DefaultConnectivityMaxEntries = 1024

	// DefaultConnectivityProbeTimeout is the default timeout of one probe.
	DefaultConnectivityProbeTimeout = 5 * time.Second
)

// ConnectivitySettings configures the process local connectivity answer cache.
//
// The zero value keeps the cache switched off and fills every lifetime with
// the documented default: a cacheStore assembled by hand, as the store tests
// do, still probes correctly through the gate but remembers nothing.
type ConnectivitySettings struct {
	// Enabled switches the cache on or off. The probe gate stays active
	// either way, it is a separate protection of the probed services.
	Enabled bool

	// SuccessTTL is how long a completed check is served, including the
	// "unreachable" conclusion of a check that answered.
	SuccessTTL time.Duration

	// FailureTTL is how long a transport level failure is remembered.
	FailureTTL time.Duration

	// Jitter is the relative random spread applied to both lifetimes, in
	// [0, 1).
	Jitter float64

	// StaleTolerance is how long an expired entry stays around, so a gate
	// refusal can hand it back instead of failing the caller.
	StaleTolerance time.Duration

	// MinInterval is the smallest interval between two probes of one proxied
	// service. Zero disables the interval, not the gate.
	MinInterval time.Duration

	// MaxConcurrency bounds the probes running at the same time.
	MaxConcurrency int

	// SweepInterval is the interval of the background sweep that keeps the
	// entries of services someone asks for fresh.
	SweepInterval time.Duration

	// HotWindow is the window in which an entry counts as hot for the sweep.
	HotWindow time.Duration

	// MaxRefreshPerTick bounds how many entries one sweep may refresh.
	MaxRefreshPerTick int

	// MaxEntries is the capacity of the LRU.
	MaxEntries int

	// ProbeTimeout bounds one probe. The cache stops waiting for a probe
	// that outlives this budget, even when the probe does not observe its
	// context, so a stuck probe cannot hold a gate slot forever.
	ProbeTimeout time.Duration

	// now is the clock, which the tests drive by hand.
	now func() time.Time
}

// DefaultConnectivitySettings returns the documented defaults of the
// connectivity answer cache.
func DefaultConnectivitySettings() ConnectivitySettings {
	return ConnectivitySettings{
		Enabled:           DefaultConnectivityEnabled,
		SuccessTTL:        DefaultConnectivitySuccessTTL,
		FailureTTL:        DefaultConnectivityFailureTTL,
		Jitter:            DefaultConnectivityJitter,
		StaleTolerance:    DefaultConnectivityStaleTolerance,
		MinInterval:       DefaultConnectivityMinInterval,
		MaxConcurrency:    DefaultConnectivityMaxConcurrency,
		SweepInterval:     DefaultConnectivitySweepInterval,
		HotWindow:         DefaultConnectivityHotWindow,
		MaxRefreshPerTick: DefaultConnectivityMaxRefreshPerTick,
		MaxEntries:        DefaultConnectivityMaxEntries,
		ProbeTimeout:      DefaultConnectivityProbeTimeout,
	}
}

// resolveConnectivitySettings fills the missing parts of a configuration with
// the documented defaults and keeps the lifetimes consistent with each other.
func resolveConnectivitySettings(settings ConnectivitySettings) ConnectivitySettings {
	resolved := settings
	if resolved.SuccessTTL <= 0 {
		resolved.SuccessTTL = DefaultConnectivitySuccessTTL
	}
	if resolved.FailureTTL <= 0 {
		resolved.FailureTTL = DefaultConnectivityFailureTTL
	}
	if resolved.FailureTTL > resolved.SuccessTTL {
		resolved.FailureTTL = resolved.SuccessTTL
	}
	if resolved.Jitter < 0 || resolved.Jitter >= 1 {
		resolved.Jitter = DefaultConnectivityJitter
	}
	if resolved.StaleTolerance <= 0 {
		resolved.StaleTolerance = 2 * resolved.SuccessTTL
	}
	if resolved.MinInterval < 0 {
		resolved.MinInterval = 0
	}
	if resolved.MaxConcurrency <= 0 {
		resolved.MaxConcurrency = DefaultConnectivityMaxConcurrency
	}
	if resolved.SweepInterval <= 0 {
		resolved.SweepInterval = DefaultConnectivitySweepInterval
	}
	if resolved.HotWindow <= 0 {
		resolved.HotWindow = DefaultConnectivityHotWindow
	}
	if resolved.MaxRefreshPerTick <= 0 {
		resolved.MaxRefreshPerTick = DefaultConnectivityMaxRefreshPerTick
	}
	if resolved.MaxEntries <= 0 {
		resolved.MaxEntries = DefaultConnectivityMaxEntries
	}
	if resolved.ProbeTimeout <= 0 {
		resolved.ProbeTimeout = DefaultConnectivityProbeTimeout
	}
	return resolved
}

// ConnectivityKey builds the cache key of one proxied service. The context
// position is joined with dots, it consists of integers so the encoding is
// unambiguous.
func ConnectivityKey(groupID, hostID uint, serverName, config string, posPath []int) string {
	positions := make([]string, 0, len(posPath))
	for _, pathElement := range posPath {
		positions = append(positions, strconv.Itoa(pathElement))
	}
	return fmt.Sprintf("%d|%d|%s|%s|%s", groupID, hostID, serverName, config, strings.Join(positions, "."))
}

// ConnectivityServerKey builds the key that groups every proxied service of
// one web server, which a configuration write invalidates at once.
func ConnectivityServerKey(groupID, hostID uint, serverName string) string {
	return fmt.Sprintf("%d|%d|%s", groupID, hostID, serverName)
}

// Provenance reports where an answer of the connectivity cache came from. It
// is internal bookkeeping for logging and tests: no API type carries it.
type Provenance struct {
	// FromCache reports that the answer was not probed for this call.
	FromCache bool

	// Stale reports that the answer is expired and was served only because
	// the gate refused a fresh probe.
	Stale bool

	// CheckedAt is the moment of the probe that produced the answer.
	CheckedAt time.Time
}

// ConnectivityProbe runs the real connectivity check of one proxied service.
type ConnectivityProbe func(ctx context.Context) (metav1.ProxyServiceInfo, error)

// connectivityEntry is one remembered answer. A failed answer is remembered
// as well when the failure happened before the backend answered: an
// unreachable backend would otherwise be dialled again by every call that
// arrives while it is down.
type connectivityEntry struct {
	key       string
	serverKey string
	info      metav1.ProxyServiceInfo
	probeErr  error
	checkedAt time.Time
	freshTill time.Time
	keepTill  time.Time
	// lastAccess is the last time a caller read the entry, the sweep uses it
	// to tell hot entries from cold ones. A background refresh keeps it so
	// the sweep cannot keep an answer hot on its own.
	lastAccess time.Time
	// probe is the probe of the last caller, which the sweep reuses to keep
	// a hot entry fresh without a caller.
	probe ConnectivityProbe
}

// connectivityFlight is what a single flight hands to the calls that waited
// for it.
type connectivityFlight struct {
	info       metav1.ProxyServiceInfo
	err        error
	origin     Provenance
	generation uint64
}

// connectivityFlightRef tracks the calls waiting on one cache key, so an
// invalidation can forget the running flight of a written server.
type connectivityFlightRef struct {
	serverKey string
	waiters   int
}

// connectivityFlightAttempts bounds how often one call retries a shared
// flight whose answer became stale because its server was invalidated.
const connectivityFlightAttempts = 3

// connectivityCache remembers the answers of the connectivity checks of the
// proxied services.
//
// It exists because a repeated connectivity check of the same proxied service
// must not become a repeated probe: the upstream firewall of the proxied
// service reads that as a port scan. The cache wraps the existing check
// unchanged, so the HTTP and the stream semantics stay with bifrost: an HTTP
// proxy pass only checks TCP, a stream proxy pass checks TCP and UDP.
type connectivityCache struct {
	settings ConnectivitySettings
	clock    func() time.Time
	gate     *connectivityGate

	mu            sync.Mutex
	recency       *list.List
	index         map[string]*list.Element
	generations   map[string]uint64
	activeFlights map[string]*connectivityFlightRef
	noise         *rand.Rand
	noiseMu       sync.Mutex

	flights singleflight.Group

	closeOnce sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
	sweepWG   sync.WaitGroup
}

// newConnectivityCache builds the cache and starts the background sweep when
// the cache is enabled.
func newConnectivityCache(settings ConnectivitySettings) *connectivityCache {
	resolved := resolveConnectivitySettings(settings)
	clock := resolved.now
	if clock == nil {
		clock = time.Now
	}
	resolved.now = nil
	c := &connectivityCache{
		settings:      resolved,
		clock:         clock,
		gate:          newConnectivityGate(resolved.MinInterval, resolved.MaxConcurrency, clock),
		recency:       list.New(),
		index:         make(map[string]*list.Element),
		generations:   make(map[string]uint64),
		activeFlights: make(map[string]*connectivityFlightRef),
		noise:         rand.New(rand.NewSource(clock().UnixNano())),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
	if resolved.Enabled && resolved.SweepInterval > 0 {
		go c.sweepLoop()
	} else {
		close(c.doneCh)
	}
	return c
}

// GetOrProbe answers a connectivity check of one proxied service, probing
// only when no usable answer is remembered.
//
// key identifies the proxied service, serverKey groups the services of one web
// server for invalidation. The given probe is the unchanged business logic of
// the store, which the cache only calls behind the gate.
func (c *connectivityCache) GetOrProbe(
	ctx context.Context, key, serverKey string, probe ConnectivityProbe,
) (metav1.ProxyServiceInfo, Provenance, error) {
	return c.getOrProbe(ctx, key, serverKey, probe, false)
}

// getOrProbe is GetOrProbe with a flag telling whether the sweep started the
// call. A background refresh keeps the caller access time of the entry.
func (c *connectivityCache) getOrProbe(
	ctx context.Context, key, serverKey string, probe ConnectivityProbe, background bool,
) (metav1.ProxyServiceInfo, Provenance, error) {
	if c == nil {
		info, err := probe(ctx)
		return info, Provenance{CheckedAt: time.Now()}, err
	}
	if !c.settings.Enabled {
		info, err := c.probeOnce(ctx, key, probe)
		return info, Provenance{CheckedAt: c.now()}, err
	}

	var zero metav1.ProxyServiceInfo
	for attempt := 0; ; attempt++ {
		if entry, ok := c.live(key); ok {
			return entry.info, Provenance{FromCache: true, CheckedAt: entry.checkedAt}, entry.probeErr
		}
		outcome, err := c.sharedFlight(ctx, key, serverKey, probe, background)
		if err != nil {
			return zero, Provenance{}, err
		}
		if outcome.generation == c.generationOf(serverKey) || attempt+1 >= connectivityFlightAttempts {
			return outcome.info, outcome.origin, outcome.err
		}
		// The server was invalidated while the flight ran, so its answer may
		// describe the old configuration; retry, joining a newer flight when
		// one is already running.
		continue
	}
}

// sharedFlight runs one probe of a key, sharing it with the calls that arrive
// while it runs.
func (c *connectivityCache) sharedFlight(
	ctx context.Context, key, serverKey string, probe ConnectivityProbe, background bool,
) (connectivityFlight, error) {
	c.trackFlight(key, serverKey)
	defer c.untrackFlight(key)

	shared, err, _ := c.flights.Do(key, func() (interface{}, error) {
		return c.runFlight(ctx, key, serverKey, probe, background)
	})
	if err != nil {
		return connectivityFlight{}, err
	}
	outcome, ok := shared.(connectivityFlight)
	if !ok {
		return connectivityFlight{}, errors.New("the connectivity cache handed back an unexpected value")
	}
	return outcome, nil
}

// runFlight answers one shared flight. A probe runs only when neither a fresh
// nor, behind a refusing gate, a tolerated answer is remembered.
func (c *connectivityCache) runFlight(
	ctx context.Context, key, serverKey string, probe ConnectivityProbe, background bool,
) (connectivityFlight, error) {
	generation := c.generationOf(serverKey)
	// Another flight may have filled the entry while this call waited for
	// its turn; serving it spares the probed service a second probe.
	if entry, ok := c.live(key); ok {
		return connectivityFlight{
			info:       entry.info,
			err:        entry.probeErr,
			origin:     Provenance{FromCache: true, CheckedAt: entry.checkedAt},
			generation: generation,
		}, nil
	}

	if err := ctx.Err(); err != nil {
		return connectivityFlight{}, err
	}
	release, gateErr := c.gate.acquire(key)
	if gateErr != nil {
		generation = c.generationOf(serverKey)
		// The probe is not allowed right now. An expired answer that is
		// still inside its tolerance window is better than a refusal: it
		// is what the caller would have received a moment earlier.
		if entry, ok := c.tolerated(key); ok {
			return connectivityFlight{
				info:       entry.info,
				err:        entry.probeErr,
				origin:     Provenance{FromCache: true, Stale: true, CheckedAt: entry.checkedAt},
				generation: generation,
			}, nil
		}
		return connectivityFlight{}, gateErr
	}
	defer release()

	generation = c.generationOf(serverKey)
	info, probeErr := c.probeWithTimeout(ctx, probe)
	checkedAt := c.now()
	c.remember(key, serverKey, probe, info, probeErr, checkedAt, generation, background)
	return connectivityFlight{
		info:       info,
		err:        probeErr,
		origin:     Provenance{CheckedAt: checkedAt},
		generation: generation,
	}, nil
}

// Peek returns a remembered successful answer without probing anything. It is
// what the service list uses to fill the socket connectivity it already knows
// about. Entries outside their tolerance window are dropped lazily.
func (c *connectivityCache) Peek(key string) (metav1.ProxyServiceInfo, bool) {
	if c == nil || !c.settings.Enabled {
		return metav1.ProxyServiceInfo{}, false
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return metav1.ProxyServiceInfo{}, false
	}
	entry, ok := element.Value.(*connectivityEntry)
	if !ok {
		return metav1.ProxyServiceInfo{}, false
	}
	if now.After(entry.keepTill) {
		c.recency.Remove(element)
		delete(c.index, key)
		return metav1.ProxyServiceInfo{}, false
	}
	if entry.probeErr != nil {
		return metav1.ProxyServiceInfo{}, false
	}
	entry.lastAccess = now
	c.recency.MoveToFront(element)
	return entry.info, true
}

// InvalidateServer drops every answer of one web server after a write changed
// the configuration the answers were probed from.
func (c *connectivityCache) InvalidateServer(serverKey string) {
	if c == nil || serverKey == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.generations == nil {
		c.generations = make(map[string]uint64)
	}
	c.generations[serverKey]++
	staleKeys := make(map[string]struct{})
	for key, element := range c.index {
		entry, ok := element.Value.(*connectivityEntry)
		if !ok || entry.serverKey != serverKey {
			continue
		}
		c.recency.Remove(element)
		delete(c.index, key)
		staleKeys[key] = struct{}{}
	}
	for key, flight := range c.activeFlights {
		if flight.serverKey == serverKey {
			staleKeys[key] = struct{}{}
		}
	}
	for key := range staleKeys {
		// Forget the running flight, so a call that arrives after the write
		// starts a fresh probe instead of waiting for the old answer.
		c.flights.Forget(key)
		c.gate.forgetTarget(key)
	}
	// Keys outside the index and the running flights still carry the old
	// interval bookkeeping when they use the documented connectivity key
	// layout.
	c.gate.forgetPrefix(serverKey + "|")
}

// generationOf returns the current invalidation generation of one web server.
func (c *connectivityCache) generationOf(serverKey string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.generations[serverKey]
}

// trackFlight records that a call waits on one cache key.
func (c *connectivityCache) trackFlight(key, serverKey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.activeFlights == nil {
		c.activeFlights = make(map[string]*connectivityFlightRef)
	}
	if ref, ok := c.activeFlights[key]; ok {
		ref.waiters++
		return
	}
	c.activeFlights[key] = &connectivityFlightRef{serverKey: serverKey, waiters: 1}
}

// untrackFlight drops one waiting call from the flight bookkeeping.
func (c *connectivityCache) untrackFlight(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ref, ok := c.activeFlights[key]
	if !ok {
		return
	}
	ref.waiters--
	if ref.waiters <= 0 {
		delete(c.activeFlights, key)
	}
}

// Close stops the background sweep and waits for the running refreshes to
// finish. It is safe to call more than once.
func (c *connectivityCache) Close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		close(c.stopCh)
		<-c.doneCh
		c.sweepWG.Wait()
	})
}

// entryCount reports how many answers are remembered, for the tests.
func (c *connectivityCache) entryCount() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.index)
}

// probeOnce runs one probe behind the gate without touching the cache.
func (c *connectivityCache) probeOnce(
	ctx context.Context, key string, probe ConnectivityProbe,
) (metav1.ProxyServiceInfo, error) {
	if err := ctx.Err(); err != nil {
		var zero metav1.ProxyServiceInfo
		return zero, err
	}
	release, err := c.gate.acquire(key)
	if err != nil {
		var zero metav1.ProxyServiceInfo
		return zero, err
	}
	defer release()
	return c.probeWithTimeout(ctx, probe)
}

// probeWithTimeout runs one probe within ProbeTimeout. The cache stops waiting
// for a probe that outlives the budget even when the probe ignores its
// context, so a stuck probe cannot hold a gate slot or a caller forever. A
// caller that goes away first gets its own context error back.
func (c *connectivityCache) probeWithTimeout(
	ctx context.Context, probe ConnectivityProbe,
) (metav1.ProxyServiceInfo, error) {
	var zero metav1.ProxyServiceInfo
	if err := ctx.Err(); err != nil {
		return zero, callerContextError(err)
	}
	if c.settings.ProbeTimeout <= 0 {
		return probe(ctx)
	}
	probeCtx, cancel := context.WithTimeout(ctx, c.settings.ProbeTimeout)
	defer cancel()

	type probeResult struct {
		info     metav1.ProxyServiceInfo
		err      error
		panicVal interface{}
		panicked bool
	}
	done := make(chan probeResult, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- probeResult{panicVal: r, panicked: true}
			}
		}()
		info, err := probe(probeCtx)
		done <- probeResult{info: info, err: err}
	}()

	select {
	case result := <-done:
		if result.panicked {
			panic(result.panicVal)
		}
		return result.info, result.err
	case <-probeCtx.Done():
		// Give a probe that answered right on its deadline the precedence,
		// so its own error is not replaced by the generic timeout failure.
		select {
		case result := <-done:
			if result.panicked {
				panic(result.panicVal)
			}
			return result.info, result.err
		default:
		}
		if err := ctx.Err(); err != nil {
			return zero, callerContextError(err)
		}
		return zero, fmt.Errorf("the connectivity probe exceeded its %s timeout: %w",
			c.settings.ProbeTimeout, context.DeadlineExceeded)
	}
}

// live returns a fresh answer and refreshes its position in the LRU.
func (c *connectivityCache) live(key string) (*connectivityEntry, bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return nil, false
	}
	entry, ok := element.Value.(*connectivityEntry)
	if !ok || !now.Before(entry.freshTill) {
		// Expired answers are dropped lazily once their tolerance window is
		// over, so the map does not grow with answers nobody will ask for
		// again.
		if ok && now.After(entry.keepTill) {
			c.recency.Remove(element)
			delete(c.index, key)
		}
		return nil, false
	}
	entry.lastAccess = now
	c.recency.MoveToFront(element)
	return entry, true
}

// tolerated returns an expired answer that is still inside its tolerance
// window. It does not refresh the LRU position: a stale answer is not a hit.
func (c *connectivityCache) tolerated(key string) (*connectivityEntry, bool) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return nil, false
	}
	entry, ok := element.Value.(*connectivityEntry)
	if !ok || now.After(entry.keepTill) {
		return nil, false
	}
	return entry, true
}

// remember stores the outcome of a probe when remembering it is useful. An
// answer probed before an invalidation of its server is dropped.
func (c *connectivityCache) remember(
	key, serverKey string, probe ConnectivityProbe,
	info metav1.ProxyServiceInfo, probeErr error, checkedAt time.Time,
	generation uint64, background bool,
) {
	ttl, worth := c.lifetime(probeErr)
	if !worth {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.generations[serverKey] != generation {
		return
	}

	lastAccess := checkedAt
	if background {
		// A background refresh is no caller access: keep the moment of the
		// last real read, so the hot window still closes when callers stop
		// asking.
		lastAccess = time.Time{}
		if element, ok := c.index[key]; ok {
			if previous, ok := element.Value.(*connectivityEntry); ok {
				lastAccess = previous.lastAccess
			}
		}
	}
	entry := &connectivityEntry{
		key:        key,
		serverKey:  serverKey,
		info:       info,
		probeErr:   probeErr,
		checkedAt:  checkedAt,
		freshTill:  checkedAt.Add(ttl),
		keepTill:   checkedAt.Add(c.settings.StaleTolerance),
		lastAccess: lastAccess,
		probe:      probe,
	}
	if element, ok := c.index[key]; ok {
		element.Value = entry
		c.recency.MoveToFront(element)
		return
	}
	c.index[key] = c.recency.PushFront(entry)

	for len(c.index) > c.settings.MaxEntries {
		victim := c.recency.Back()
		if victim == nil {
			break
		}
		c.recency.Remove(victim)
		if evicted, ok := victim.Value.(*connectivityEntry); ok {
			delete(c.index, evicted.key)
		}
	}
}

// lifetime reports how long an answer may be served and whether it is worth
// remembering at all.
func (c *connectivityCache) lifetime(probeErr error) (time.Duration, bool) {
	if probeErr == nil {
		return c.spread(c.settings.SuccessTTL), true
	}
	// A caller that went away ended the wait for its own call; the probe
	// concluded nothing about the proxied service, so its cancellation must
	// not be served to the next caller.
	if isCallerCancellation(probeErr) {
		return 0, false
	}
	// A failure of the credential or of the request is an answer about the
	// caller, not about the reachability of the proxied service: remembering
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
	case code.IsCode(probeErr, code.ErrBackendUnavailable), isTransportFailure(probeErr):
		return c.spread(c.settings.FailureTTL), true
	}
	return 0, false
}

// connectivityCallerError marks a failure that comes from the caller running
// out of time rather than from an answer of the probed service. It keeps the
// original context error in the chain, so the caller still sees its own error.
type connectivityCallerError struct {
	err error
}

// Error implements error.
func (e *connectivityCallerError) Error() string { return e.err.Error() }

// Unwrap keeps the standard error chain working.
func (e *connectivityCallerError) Unwrap() error { return e.err }

// callerContextError keeps a caller side deadline distinguishable from a probe
// timeout: after unwrapping both look like context.DeadlineExceeded, but only
// the probe timeout says something about the proxied service. A cancellation
// needs no wrapper, the caller cancellation check recognizes it directly.
func callerContextError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &connectivityCallerError{err: err}
	}
	return err
}

// isCallerCancellation reports whether a failure is the caller giving up on
// its own call rather than an answer about the proxied service.
func isCallerCancellation(err error) bool {
	var callerErr *connectivityCallerError
	if errors.As(err, &callerErr) {
		return true
	}
	return errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled
}

// spread applies the configured relative noise to a lifetime, so the entries
// do not expire in lockstep.
func (c *connectivityCache) spread(base time.Duration) time.Duration {
	if c.settings.Jitter <= 0 {
		return base
	}
	c.noiseMu.Lock()
	factor := 1 + (c.noise.Float64()*2-1)*c.settings.Jitter
	c.noiseMu.Unlock()
	if factor <= 0 {
		factor = 1
	}
	return time.Duration(float64(base) * factor)
}

// now reads the clock, tolerating a cache built without one.
func (c *connectivityCache) now() time.Time {
	if c == nil || c.clock == nil {
		return time.Now()
	}
	return c.clock()
}

// sweepLoop keeps the answers of hot proxied services fresh.
func (c *connectivityCache) sweepLoop() {
	defer close(c.doneCh)
	ticker := time.NewTicker(c.settings.SweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.sweepOnce()
		}
	}
}

// sweepRefresh is one entry the sweep hands to a refresh goroutine.
type sweepRefresh struct {
	key       string
	serverKey string
	probe     ConnectivityProbe
}

// sweepOnce refreshes at most MaxRefreshPerTick hot entries whose fresh
// window is over. The refreshes share the single flight and the gate with the
// caller driven probes, so a sweep never emits more probes than the gate
// allows.
func (c *connectivityCache) sweepOnce() {
	now := c.now()
	candidates := make([]sweepRefresh, 0)
	c.mu.Lock()
	for element := c.recency.Front(); element != nil; element = element.Next() {
		entry, ok := element.Value.(*connectivityEntry)
		if !ok || entry.probe == nil {
			continue
		}
		if now.Sub(entry.lastAccess) > c.settings.HotWindow {
			continue
		}
		if now.Before(entry.freshTill) {
			continue
		}
		candidates = append(candidates, sweepRefresh{
			key:       entry.key,
			serverKey: entry.serverKey,
			probe:     entry.probe,
		})
		if len(candidates) >= c.settings.MaxRefreshPerTick {
			break
		}
	}
	c.mu.Unlock()

	for _, candidate := range candidates {
		select {
		case <-c.stopCh:
			return
		default:
		}
		c.sweepWG.Add(1)
		go func(item sweepRefresh) {
			defer c.sweepWG.Done()
			select {
			case <-c.stopCh:
				return
			default:
			}
			// The cache bounds the probe itself with ProbeTimeout, so the
			// sweep does not need a deadline of its own here.
			_, _, _ = c.getOrProbe(context.Background(), item.key, item.serverKey, item.probe, true)
		}(candidate)
	}
}

// connectivityGate bounds the real probes: a minimum interval between two
// probes of the same proxied service and a ceiling on the probes running at
// the same time.
type connectivityGate struct {
	interval time.Duration
	slots    chan struct{}
	clock    func() time.Time

	mu        sync.Mutex
	lastProbe map[string]time.Time
}

// newConnectivityGate builds the gate of the connectivity cache.
func newConnectivityGate(interval time.Duration, maxConcurrency int, clock func() time.Time) *connectivityGate {
	if clock == nil {
		clock = time.Now
	}
	gate := &connectivityGate{
		interval:  interval,
		clock:     clock,
		lastProbe: make(map[string]time.Time),
	}
	if maxConcurrency > 0 {
		gate.slots = make(chan struct{}, maxConcurrency)
	}
	return gate
}

// acquire reserves one probe of the target and returns the function that
// releases it once the probe is over. A refused probe comes back as
// ErrProbeThrottled carrying the delay after which the caller may ask again.
func (g *connectivityGate) acquire(target string) (func(), error) {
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
				return nil, newConnectivityThrottledError(delay,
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
			// Without a minimum interval there is no delay to promise: the
			// caller succeeds as soon as a running probe finishes.
			if g.interval <= 0 {
				return nil, newConnectivityThrottledErrorWithoutDelay(
					"too many connectivity probes are running at the same time, retry once a running probe finished")
			}
			return nil, newConnectivityThrottledError(g.interval,
				"too many connectivity probes are running at the same time, retry in %s",
				g.interval.Round(time.Millisecond))
		}
	}
	// The interval is counted from the start of the probe: a probe that fails
	// protects the target just like a probe that succeeds.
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

// forgetTarget drops the interval bookkeeping of one target, so a
// configuration write is probed again without waiting for the old interval.
func (g *connectivityGate) forgetTarget(target string) {
	if g == nil || target == "" {
		return
	}
	g.mu.Lock()
	delete(g.lastProbe, target)
	g.mu.Unlock()
}

// forgetPrefix drops the interval bookkeeping of every target of one server.
func (g *connectivityGate) forgetPrefix(prefix string) {
	if g == nil || prefix == "" {
		return
	}
	g.mu.Lock()
	for target := range g.lastProbe {
		if strings.HasPrefix(target, prefix) {
			delete(g.lastProbe, target)
		}
	}
	g.mu.Unlock()
}

// forget drops targets nobody probed for a while, so the bookkeeping does not
// grow with every distinct configuration ever probed.
func (g *connectivityGate) forget(now time.Time) {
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

// connectivityRetryableCause carries the retry delay of a rejected probe. It
// is the cause of the coded error the throttled failures return, which keeps
// the delay reachable through the error chain.
type connectivityRetryableCause struct {
	retryAfter time.Duration
	reason     error
}

// Error implements error.
func (c *connectivityRetryableCause) Error() string { return c.reason.Error() }

// Cause implements the causer contract of the component-base errors package.
func (c *connectivityRetryableCause) Cause() error { return c.reason }

// Unwrap keeps the standard error chain working.
func (c *connectivityRetryableCause) Unwrap() error { return c.reason }

// RetryAfter reports when the caller may probe again.
func (c *connectivityRetryableCause) RetryAfter() time.Duration { return c.retryAfter }

// connectivityThrottleReason is the fixed text of a rejected probe.
const connectivityThrottleReason = "the connectivity probe was rejected to protect the probed service"

// newConnectivityThrottledError builds an ErrProbeThrottled failure carrying
// the retry delay.
func newConnectivityThrottledError(retryAfter time.Duration, format string, args ...interface{}) error {
	return code.WrapC(
		&connectivityRetryableCause{retryAfter: retryAfter, reason: fmt.Errorf(format, args...)},
		code.ErrProbeThrottled,
		connectivityThrottleReason)
}

// newConnectivityThrottledErrorWithoutDelay builds an ErrProbeThrottled
// failure that promises no retry delay.
func newConnectivityThrottledErrorWithoutDelay(format string, args ...interface{}) error {
	return code.WrapC(
		fmt.Errorf(format, args...),
		code.ErrProbeThrottled,
		connectivityThrottleReason)
}

// isTransportFailure reports whether a failure happened before the backend
// answered at all: a dial failure, a timeout, a broken connection. A caller
// side deadline carries context.DeadlineExceeded too, so it is excluded
// explicitly. The check also recognizes the gRPC status codes a client
// receives when the bifrost agent is unreachable, since those failures carry
// no net.Error.
func isTransportFailure(err error) bool {
	var callerErr *connectivityCallerError
	if errors.As(err, &callerErr) {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if grpcCode := status.Code(err); grpcCode == codes.Unavailable || grpcCode == codes.DeadlineExceeded {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}
