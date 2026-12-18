package probe

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	cbErrors "github.com/ClessLi/component-base/pkg/errors"
)

// fakeClock is a hand driven clock shared by a cache and its gate.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// newFakeClock returns a clock frozen at a fixed moment.
func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2025, time.January, 1, 12, 0, 0, 0, time.UTC)}
}

// Now reads the frozen moment.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// recorder counts the real probes and serves the canned outcome.
type recorder struct {
	mu    sync.Mutex
	calls int
	value string
	err   error
	run   func(context.Context) (string, error)
}

// probe implements the probe function the cache calls.
func (r *recorder) probe(ctx context.Context) (string, error) {
	r.mu.Lock()
	r.calls++
	run, value, err := r.run, r.value, r.err
	r.mu.Unlock()
	if run != nil {
		return run(ctx)
	}
	return value, err
}

// count reports how often the real probe ran.
func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

// newTestCache builds a cache and the gate it drives on one fake clock.
func newTestCache(t *testing.T, settings *CacheSettings, gate *GateSettings) (*Cache[string], *fakeClock) {
	t.Helper()
	clock := newFakeClock()
	return newCache[string](settings, newGate(gate, clock.Now), clock.Now), clock
}

// testCacheSettings returns a deterministic cache configuration without jitter.
func testCacheSettings() *CacheSettings {
	return &CacheSettings{
		Enabled:           true,
		SuccessTTL:        30 * time.Second,
		FailureTTL:        5 * time.Second,
		Jitter:            0,
		MaxEntries:        16,
		IdentityIsolation: true,
		InvalidateOnWrite: true,
	}
}

// testGateSettings returns a gate that never refuses, to isolate the cache.
func testGateSettings() *GateSettings { return &GateSettings{} }

// testKey returns the identity of the answer under test.
func testKey() Identity {
	return NewIdentity(AnonymousCaller, "web.example.com", "nginx.conf", []int{1})
}

// testTarget returns the probed service of the answer under test.
func testTarget() Identity {
	return Target("web.example.com", "nginx.conf", []int{1})
}

// retryDelay walks the failure chain for the retry delay of a throttled probe.
func retryDelay(err error) (time.Duration, bool) {
	for err != nil {
		if carrier, ok := err.(interface{ RetryAfter() time.Duration }); ok {
			return carrier.RetryAfter(), true
		}
		err = cbErrors.Unwrap(err)
	}
	return 0, false
}

// failureChain renders every message of a failure chain, the way the error
// encoder publishes them.
func failureChain(err error) string {
	parts := make([]string, 0, 4)
	for current := err; current != nil; current = cbErrors.Unwrap(current) {
		parts = append(parts, current.Error())
	}
	return strings.Join(parts, " | ")
}

// TestCacheServesRepeatedAnswersFromMemory verifies a repeated check of the
// same answer does not probe again.
func TestCacheServesRepeatedAnswersFromMemory(t *testing.T) {
	cache, clock := newTestCache(t, testCacheSettings(), testGateSettings())
	probe := &recorder{value: "ok"}
	checkedAt := clock.Now()

	value, origin, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
	if err != nil || value != "ok" {
		t.Fatalf("the first check answered %q, %v", value, err)
	}
	if origin.FromCache || origin.Stale || !origin.CheckedAt.Equal(checkedAt) {
		t.Fatalf("unexpected provenance of the probed answer: %+v", origin)
	}

	value, origin, err = cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
	if err != nil || value != "ok" {
		t.Fatalf("the repeated check answered %q, %v", value, err)
	}
	if !origin.FromCache || origin.Stale {
		t.Fatalf("the repeated check did not come from the cache: %+v", origin)
	}
	if !origin.CheckedAt.Equal(checkedAt) {
		t.Fatalf("the repeated check reports %v, want the moment of the probe %v", origin.CheckedAt, checkedAt)
	}
	if got := probe.count(); got != 1 {
		t.Fatalf("the repeated check probed again: %d probes", got)
	}
}

// TestCacheStopsServingAtTheSuccessTTL verifies the boundary of the success
// lifetime: the answer is served right up to the deadline and probed again at
// it.
func TestCacheStopsServingAtTheSuccessTTL(t *testing.T) {
	settings := testCacheSettings()
	settings.SuccessTTL = 10 * time.Second
	cache, clock := newTestCache(t, settings, testGateSettings())
	probe := &recorder{value: "ok"}
	call := func() (Provenance, error) {
		_, origin, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
		return origin, err
	}

	if _, err := call(); err != nil {
		t.Fatalf("the first check failed: %v", err)
	}

	clock.Advance(10*time.Second - time.Nanosecond)
	if origin, err := call(); err != nil || !origin.FromCache {
		t.Fatalf("the answer expired inside its lifetime: %+v, %v", origin, err)
	}

	clock.Advance(time.Nanosecond)
	if origin, err := call(); err != nil || origin.FromCache {
		t.Fatalf("the answer survived its lifetime: %+v, %v", origin, err)
	}
	if got := probe.count(); got != 2 {
		t.Fatalf("the expired answer was not probed again: %d probes", got)
	}
}

// TestCacheRemembersATransportFailureForTheFailureTTL verifies an unreachable
// backend is remembered for the failure lifetime and not for the success one.
func TestCacheRemembersATransportFailureForTheFailureTTL(t *testing.T) {
	settings := testCacheSettings()
	settings.FailureTTL = 5 * time.Second
	cache, clock := newTestCache(t, settings, testGateSettings())
	probe := &recorder{err: context.DeadlineExceeded}
	call := func() (Provenance, error) {
		_, origin, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
		return origin, err
	}

	if _, err := call(); err == nil {
		t.Fatal("the failed probe answered no error")
	}

	clock.Advance(4 * time.Second)
	origin, err := call()
	if err == nil {
		t.Fatal("the remembered failure lost its error")
	}
	if !origin.FromCache {
		t.Fatalf("the failure was not remembered: %+v", origin)
	}
	if got := probe.count(); got != 1 {
		t.Fatalf("the remembered failure probed again: %d probes", got)
	}

	clock.Advance(2 * time.Second)
	if _, err := call(); err == nil {
		t.Fatal("the failure after its lifetime answered no error")
	}
	if got := probe.count(); got != 2 {
		t.Fatalf("the failure survived its lifetime: %d probes", got)
	}
}

// TestCacheDoesNotRememberAnswersAboutTheCaller verifies a failure of the
// credential or of the request is never remembered: doing so would deny the
// next caller a legitimate probe.
func TestCacheDoesNotRememberAnswersAboutTheCaller(t *testing.T) {
	cases := []struct {
		name    string
		failure error
	}{
		{name: "an absent credential", failure: code.WrapC(
			cbErrors.New("no sign-in"), code.ErrAuthTokenMissing, "the request is not signed in to Heimdallr")},
		{name: "a rejected credential", failure: code.WrapC(
			cbErrors.New("bad token"), code.ErrAuthTokenInvalid, "the token was rejected")},
		{name: "an expired credential", failure: code.WrapC(
			cbErrors.New("old token"), code.ErrAuthTokenExpired, "the token expired")},
		{name: "a denied permission", failure: code.WrapC(
			cbErrors.New("denied"), code.ErrPermissionDenied, "the caller is not allowed")},
		{name: "an invalid request", failure: code.WrapC(
			cbErrors.New("bad request"), code.ErrInvalidArgument, "the request is invalid")},
		{name: "a missing confirmation", failure: code.WrapC(
			cbErrors.New("no confirm"), code.ErrConfirmRequired, "the write needs a confirmation")},
		{name: "an undecided backend failure", failure: cbErrors.New("the backend answered nonsense")},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			cache, _ := newTestCache(t, testCacheSettings(), testGateSettings())
			probe := &recorder{err: testCase.failure}

			for i := 0; i < 2; i++ {
				if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); err == nil {
					t.Fatal("the failed probe answered no error")
				}
			}
			if got := probe.count(); got != 2 {
				t.Fatalf("the answer about the caller was remembered: %d probes", got)
			}
			if got := cache.entryCount(); got != 0 {
				t.Fatalf("the answer about the caller took %d entries", got)
			}
		})
	}
}

// TestCacheMergesConcurrentProbes verifies concurrent checks of one answer share
// one real probe.
func TestCacheMergesConcurrentProbes(t *testing.T) {
	cache, _ := newTestCache(t, testCacheSettings(), testGateSettings())
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var once sync.Once
	probe := &recorder{run: func(context.Context) (string, error) {
		once.Do(func() { entered <- struct{}{} })
		<-release
		return "ok", nil
	}}

	const callers = 8
	failures := make(chan string, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
			if err != nil {
				failures <- err.Error()
				return
			}
			if value != "ok" {
				failures <- "answer " + value
			}
		}()
	}

	// Wait for the flight to start, then give the remaining callers time to
	// join it before the probe completes.
	<-entered
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(failures)

	for failure := range failures {
		t.Fatalf("a concurrent check failed: %s", failure)
	}
	if got := probe.count(); got != 1 {
		t.Fatalf("concurrent checks ran %d probes, want 1", got)
	}
}

// TestCacheServesTheStaleAnswerWhenTheGateRefuses verifies an expired answer
// inside its tolerance window is served when the gate refuses a fresh probe,
// and that nothing is served once the window is over.
func TestCacheServesTheStaleAnswerWhenTheGateRefuses(t *testing.T) {
	cases := []struct {
		name      string
		failure   error
		wantError bool
	}{
		{name: "a stale answer", wantError: false},
		{name: "a stale failure", failure: context.DeadlineExceeded, wantError: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			settings := testCacheSettings()
			settings.SuccessTTL = time.Second
			settings.FailureTTL = time.Second
			cache, clock := newTestCache(t, settings, &GateSettings{MinInterval: 10 * time.Second})
			probe := &recorder{value: "ok", err: testCase.failure}

			if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); (err != nil) != testCase.wantError {
				t.Fatalf("the first check answered %v, want an error: %t", err, testCase.wantError)
			}

			// Past the lifetime, inside the tolerance window: the answer
			// is stale but still better than a refusal.
			clock.Advance(1500 * time.Millisecond)
			_, origin, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
			if (err != nil) != testCase.wantError {
				t.Fatalf("the stale answer answered %v, want an error: %t", err, testCase.wantError)
			}
			if !origin.FromCache || !origin.Stale {
				t.Fatalf("the refused probe did not serve the stale answer: %+v", origin)
			}
			if got := probe.count(); got != 1 {
				t.Fatalf("the stale answer probed again: %d probes", got)
			}

			// Past the tolerance window there is nothing left to serve.
			clock.Advance(time.Second)
			if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); !code.IsCode(err, code.ErrProbeThrottled) {
				t.Fatalf("the refusal after the tolerance window answered %v", err)
			}
			if got := probe.count(); got != 1 {
				t.Fatalf("the refused probe ran anyway: %d probes", got)
			}
		})
	}
}

// TestCacheEvictsTheLeastRecentlyUsedAnswer verifies the capacity of the LRU
// and that a hit refreshes the position of its answer.
func TestCacheEvictsTheLeastRecentlyUsedAnswer(t *testing.T) {
	settings := testCacheSettings()
	settings.MaxEntries = 2
	cache, _ := newTestCache(t, settings, testGateSettings())
	probe := &recorder{value: "ok"}
	call := func(server string) Provenance {
		key := NewIdentity(AnonymousCaller, server, "nginx.conf", nil)
		target := Target(server, "nginx.conf", nil)
		_, origin, err := cache.GetOrProbe(context.Background(), key, target, probe.probe)
		if err != nil {
			t.Fatalf("the check of %s failed: %v", server, err)
		}
		return origin
	}

	call("a.example.com")
	call("b.example.com")
	if origin := call("b.example.com"); !origin.FromCache {
		t.Fatal("the cached answer of b was not a hit")
	}
	call("c.example.com")
	if got := cache.entryCount(); got != 2 {
		t.Fatalf("the cache keeps %d entries, want the capacity 2", got)
	}

	// a was the least recently used answer when c arrived.
	before := probe.count()
	if origin := call("a.example.com"); origin.FromCache {
		t.Fatal("the evicted answer of a was still served")
	}
	if got := probe.count(); got != before+1 {
		t.Fatalf("the evicted answer was not probed again: %d probes", got)
	}
	// The fresh answer of c and the re-probed answer of a survived; b, the
	// least recently used one, was the victim.
	if origin := call("c.example.com"); !origin.FromCache {
		t.Fatal("the freshest answer of c was evicted")
	}
	if origin := call("a.example.com"); !origin.FromCache {
		t.Fatal("the re-probed answer of a was evicted")
	}
	if origin := call("b.example.com"); origin.FromCache {
		t.Fatal("the least recently used answer of b was not evicted")
	}
}

// TestCacheDisabledStillGatesTheProbe verifies the gate stays active when the
// cache is switched off, and that both together never refuse anything when
// neither is limited.
func TestCacheDisabledStillGatesTheProbe(t *testing.T) {
	disabled := testCacheSettings()
	disabled.Enabled = false

	t.Run("the gate stays active", func(t *testing.T) {
		cache, _ := newTestCache(t, disabled, &GateSettings{MinInterval: 5 * time.Second})
		probe := &recorder{value: "ok"}

		if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); err != nil {
			t.Fatalf("the first check was rejected: %v", err)
		}
		if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); !code.IsCode(err, code.ErrProbeThrottled) {
			t.Fatalf("the repeated check answered %v, want a throttled failure", err)
		}
		if got := probe.count(); got != 1 {
			t.Fatalf("the disabled cache remembered the answer: %d probes", got)
		}
	})

	t.Run("neither is limited", func(t *testing.T) {
		cache, _ := newTestCache(t, disabled, testGateSettings())
		probe := &recorder{value: "ok"}
		for i := 0; i < 2; i++ {
			if _, _, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); err != nil {
				t.Fatalf("check %d was rejected: %v", i, err)
			}
		}
		if got := probe.count(); got != 2 {
			t.Fatalf("the disabled cache answered %d probes, want 2", got)
		}
	})
}

// TestCacheInvalidatesTheAnswersOfOneServer verifies a write drops the answers
// of the server it changed, and only those.
func TestCacheInvalidatesTheAnswersOfOneServer(t *testing.T) {
	cache, _ := newTestCache(t, testCacheSettings(), testGateSettings())
	probe := &recorder{value: "ok"}
	call := func(server string) Provenance {
		key := NewIdentity(AnonymousCaller, server, "nginx.conf", nil)
		target := Target(server, "nginx.conf", nil)
		_, origin, err := cache.GetOrProbe(context.Background(), key, target, probe.probe)
		if err != nil {
			t.Fatalf("the check of %s failed: %v", server, err)
		}
		return origin
	}

	call("web1.example.com")
	call("web2.example.com")
	cache.Invalidate("web1.example.com")
	if got := cache.entryCount(); got != 1 {
		t.Fatalf("the invalidation left %d entries, want 1", got)
	}
	if origin := call("web2.example.com"); !origin.FromCache {
		t.Fatal("the invalidation dropped the answer of another server")
	}
	if origin := call("web1.example.com"); origin.FromCache {
		t.Fatal("the invalidation kept the answer of the written server")
	}

	// Without the knob the answers survive a write.
	kept := testCacheSettings()
	kept.InvalidateOnWrite = false
	cache, _ = newTestCache(t, kept, testGateSettings())
	call("web1.example.com")
	cache.Invalidate("web1.example.com")
	if got := cache.entryCount(); got != 1 {
		t.Fatalf("the disabled invalidation dropped %d entries", got)
	}
}

// TestCacheFallsBackToTheDefaults verifies a nil configuration and a zero
// capacity fall back to the documented defaults instead of refusing every
// answer.
func TestCacheFallsBackToTheDefaults(t *testing.T) {
	settings := testCacheSettings()
	settings.MaxEntries = 0
	cache, _ := newTestCache(t, settings, testGateSettings())
	probe := &recorder{value: "ok"}

	for _, server := range []string{"a.example.com", "b.example.com", "c.example.com"} {
		key := NewIdentity(AnonymousCaller, server, "nginx.conf", nil)
		target := Target(server, "nginx.conf", nil)
		if _, _, err := cache.GetOrProbe(context.Background(), key, target, probe.probe); err != nil {
			t.Fatalf("the check of %s failed: %v", server, err)
		}
	}
	if got := cache.entryCount(); got != 3 {
		t.Fatalf("the cache keeps %d entries, want the default capacity", got)
	}
	if !cache.IsolatesByIdentity() {
		t.Fatal("the default settings do not isolate the answers by caller")
	}

	fallback, _ := newTestCache(t, nil, nil)
	if _, _, err := fallback.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe); err != nil {
		t.Fatalf("the cache built from nil settings failed: %v", err)
	}
}

// TestNilCacheProbesStraightThrough verifies a nil cache is a working plain
// probe, which the store accepts.
func TestNilCacheProbesStraightThrough(t *testing.T) {
	var cache *Cache[string]
	probe := &recorder{value: "ok"}

	value, origin, err := cache.GetOrProbe(context.Background(), testKey(), testTarget(), probe.probe)
	if err != nil || value != "ok" {
		t.Fatalf("the nil cache answered %q, %v", value, err)
	}
	if origin.FromCache || origin.Stale || origin.CheckedAt.IsZero() {
		t.Fatalf("unexpected provenance of the nil cache: %+v", origin)
	}

	cache.Invalidate("web.example.com")
	if got := cache.entryCount(); got != 0 {
		t.Fatalf("the nil cache reports %d entries", got)
	}
	if cache.IsolatesByIdentity() {
		t.Fatal("the nil cache isolates the answers by caller")
	}
}

// TestCacheSpreadKeepsTheLifetimeInsideTheJitter verifies the noise never
// drives a lifetime outside the configured band.
func TestCacheSpreadKeepsTheLifetimeInsideTheJitter(t *testing.T) {
	settings := testCacheSettings()
	settings.Jitter = 0.5
	cache, _ := newTestCache(t, settings, testGateSettings())
	const base = 10 * time.Second

	for i := 0; i < 500; i++ {
		spread := cache.spread(base)
		if spread < base/2 || spread > 3*base/2 {
			t.Fatalf("the jitter drove %v outside the band of %v", spread, base)
		}
	}

	fixed := testCacheSettings()
	fixed.Jitter = 0
	fixedCache, _ := newTestCache(t, fixed, testGateSettings())
	if spread := fixedCache.spread(base); spread != base {
		t.Fatalf("without jitter the lifetime is %v, want %v", spread, base)
	}
}
