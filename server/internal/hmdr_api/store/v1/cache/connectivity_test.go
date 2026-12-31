package cache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	metav1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/code"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeConnectivityClock drives the lifetimes of the cached answers by hand.
type fakeConnectivityClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeConnectivityClock() *fakeConnectivityClock {
	return &fakeConnectivityClock{now: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeConnectivityClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeConnectivityClock) Advance(duration time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(duration)
}

// connectivityTestSettings returns settings with fixed lifetimes and no
// jitter, so the tests can assert the exact moments of the cache.
func connectivityTestSettings(clock *fakeConnectivityClock, mutate func(*ConnectivitySettings)) ConnectivitySettings {
	settings := ConnectivitySettings{
		Enabled:           true,
		SuccessTTL:        10 * time.Second,
		FailureTTL:        2 * time.Second,
		Jitter:            0,
		StaleTolerance:    20 * time.Second,
		MinInterval:       0,
		MaxConcurrency:    4,
		SweepInterval:     time.Hour,
		HotWindow:         time.Hour,
		MaxRefreshPerTick: 32,
		MaxEntries:        16,
		ProbeTimeout:      time.Second,
		now:               clock.Now,
	}
	if mutate != nil {
		mutate(&settings)
	}
	return settings
}

// newTestConnectivityCache builds a cache over the fake clock and stops its
// sweep when the test ends.
func newTestConnectivityCache(t *testing.T, settings ConnectivitySettings) *connectivityCache {
	t.Helper()
	c := newConnectivityCache(settings)
	t.Cleanup(c.Close)
	return c
}

// rememberedEntry returns the remembered answer of one proxied service, for
// the tests that assert the lifetimes directly.
func (c *connectivityCache) rememberedEntry(key string) *connectivityEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.index[key]
	if !ok {
		return nil
	}
	entry, _ := element.Value.(*connectivityEntry)
	return entry
}

// namedConnectivityProbe counts its calls and answers the given name.
func namedConnectivityProbe(calls *int32, name string) ConnectivityProbe {
	return func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(calls, 1)
		return metav1.ProxyServiceInfo{ServerName: name}, nil
	}
}

func Test_connectivityCache_GetOrProbe_ServesFreshAnswerUntilSuccessTTL(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	start := clock.Now()

	var calls int32
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "first"),
	)
	if err != nil {
		t.Fatalf("the first GetOrProbe() error = %v", err)
	}
	if info.ServerName != "first" {
		t.Fatalf("the first GetOrProbe() answered %q, want %q", info.ServerName, "first")
	}
	if origin.FromCache || origin.Stale || !origin.CheckedAt.Equal(start) {
		t.Fatalf("the first GetOrProbe() origin = %+v, want a probe at %s", origin, start)
	}

	clock.Advance(9 * time.Second)
	info, origin, err = c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "second"),
	)
	if err != nil {
		t.Fatalf("the cached GetOrProbe() error = %v", err)
	}
	if info.ServerName != "first" || !origin.FromCache || origin.Stale || !origin.CheckedAt.Equal(start) {
		t.Fatalf("the cached GetOrProbe() = (%+v, %+v), want the remembered answer probed at %s", info, origin, start)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times inside the fresh lifetime, want 1", got)
	}

	// The fresh lifetime ends exactly at the success TTL, so a probe at the
	// boundary is due again.
	clock.Advance(1 * time.Second)
	info, origin, err = c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "third"),
	)
	if err != nil {
		t.Fatalf("the expired GetOrProbe() error = %v", err)
	}
	if info.ServerName != "third" || origin.FromCache || !origin.CheckedAt.Equal(start.Add(10*time.Second)) {
		t.Fatalf("the expired GetOrProbe() = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times after the fresh lifetime, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_RemembersTransportFailures(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	start := clock.Now()
	transportErr := fmt.Errorf("dial tcp: %w", context.DeadlineExceeded)

	var calls int32
	probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		return metav1.ProxyServiceInfo{}, transportErr
	}

	_, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the first GetOrProbe() error = %v, want the transport failure", err)
	}
	if origin.FromCache || !origin.CheckedAt.Equal(start) {
		t.Fatalf("the first GetOrProbe() origin = %+v, want a probe at %s", origin, start)
	}

	clock.Advance(time.Second)
	_, origin, err = c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the cached GetOrProbe() error = %v, want the remembered failure", err)
	}
	if !origin.FromCache || origin.Stale || !origin.CheckedAt.Equal(start) {
		t.Fatalf("the cached GetOrProbe() origin = %+v, want the remembered failure", origin)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times inside the failure lifetime, want 1", got)
	}

	clock.Advance(2 * time.Second)
	_, origin, err = c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the expired GetOrProbe() error = %v, want the transport failure", err)
	}
	if origin.FromCache {
		t.Fatalf("the expired GetOrProbe() origin = %+v, want a fresh probe", origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times after the failure lifetime, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_AppliesJitterWithinBounds(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.Jitter = 0.5
		s.MaxEntries = 128
	}))
	start := clock.Now()

	for i := 0; i < 64; i++ {
		key := fmt.Sprintf("key-%d", i)
		if _, _, err := c.GetOrProbe(context.Background(), key, "server-a", func(context.Context) (metav1.ProxyServiceInfo, error) {
			return metav1.ProxyServiceInfo{}, nil
		}); err != nil {
			t.Fatalf("GetOrProbe(%s) error = %v", key, err)
		}
		entry := c.rememberedEntry(key)
		if entry == nil {
			t.Fatalf("GetOrProbe(%s) remembered no answer", key)
		}
		if !entry.checkedAt.Equal(start) {
			t.Fatalf("GetOrProbe(%s) checked at %s, want %s", key, entry.checkedAt, start)
		}
		lifetime := entry.freshTill.Sub(entry.checkedAt)
		if lifetime < 5*time.Second || lifetime >= 15*time.Second {
			t.Fatalf("GetOrProbe(%s) lifetime = %s, want within the jittered bounds [5s, 15s)", key, lifetime)
		}
	}
}

func Test_connectivityCache_GetOrProbe_RemembersBackendFailuresOnly(t *testing.T) {
	tests := []struct {
		name     string
		probeErr error
	}{
		{name: "backend unavailable", probeErr: code.WithCode(code.ErrBackendUnavailable, "the backend is down")},
		{name: "url error", probeErr: &url.Error{Op: "dial", URL: "http://127.0.0.1:8080", Err: errors.New("connection refused")}},
		{name: "net error", probeErr: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}},
		{name: "deadline exceeded", probeErr: context.DeadlineExceeded},
		{name: "unexpected eof", probeErr: io.ErrUnexpectedEOF},
		{name: "grpc unavailable", probeErr: status.Error(codes.Unavailable, "connection error: desc = \"transport: Error while dialing: connection refused\"")},
		{name: "grpc deadline exceeded", probeErr: status.Error(codes.DeadlineExceeded, "context deadline exceeded")},
		{name: "wrapped grpc unavailable", probeErr: fmt.Errorf("connectivity check: %w", status.Error(codes.Unavailable, "transport is closing"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeConnectivityClock()
			c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
				s.FailureTTL = 3 * time.Second
			}))
			var calls int32
			probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
				atomic.AddInt32(&calls, 1)
				return metav1.ProxyServiceInfo{}, tt.probeErr
			}

			if _, _, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe); err == nil {
				t.Fatal("GetOrProbe() error = nil, want the backend failure")
			}
			entry := c.rememberedEntry("key-a")
			if entry == nil {
				t.Fatal("GetOrProbe() remembered no failure")
			}
			if lifetime := entry.freshTill.Sub(entry.checkedAt); lifetime != 3*time.Second {
				t.Fatalf("the remembered failure lifetime = %s, want %s", lifetime, 3*time.Second)
			}

			clock.Advance(2 * time.Second)
			_, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
			if err == nil {
				t.Fatal("the cached GetOrProbe() error = nil, want the remembered failure")
			}
			if !origin.FromCache {
				t.Fatalf("the cached GetOrProbe() origin = %+v, want a cached failure", origin)
			}
			if got := atomic.LoadInt32(&calls); got != 1 {
				t.Fatalf("the probe ran %d times inside the failure lifetime, want 1", got)
			}

			clock.Advance(2 * time.Second)
			if _, _, err = c.GetOrProbe(context.Background(), "key-a", "server-a", probe); err == nil {
				t.Fatal("the expired GetOrProbe() error = nil, want the backend failure")
			}
			if got := atomic.LoadInt32(&calls); got != 2 {
				t.Fatalf("the probe ran %d times after the failure lifetime, want 2", got)
			}
		})
	}
}

func Test_connectivityCache_GetOrProbe_SkipsRememberingCallerFailures(t *testing.T) {
	tests := []struct {
		name     string
		probeErr error
	}{
		{name: "auth token missing", probeErr: code.WithCode(code.ErrAuthTokenMissing, "missing token")},
		{name: "auth token invalid", probeErr: code.WithCode(code.ErrAuthTokenInvalid, "invalid token")},
		{name: "auth token expired", probeErr: code.WithCode(code.ErrAuthTokenExpired, "expired token")},
		{name: "permission denied", probeErr: code.WithCode(code.ErrPermissionDenied, "permission denied")},
		{name: "invalid argument", probeErr: code.WithCode(code.ErrInvalidArgument, "invalid argument")},
		{name: "confirm required", probeErr: code.WithCode(code.ErrConfirmRequired, "confirm required")},
		{name: "probe throttled", probeErr: code.WithCode(code.ErrProbeThrottled, "probe throttled")},
		{name: "context canceled", probeErr: context.Canceled},
		{name: "wrapped context canceled", probeErr: fmt.Errorf("probe: %w", context.Canceled)},
		{name: "grpc canceled", probeErr: status.Error(codes.Canceled, "caller canceled")},
		{name: "wrapped grpc canceled", probeErr: fmt.Errorf("connectivity check: %w", status.Error(codes.Canceled, "caller canceled"))},
		{name: "grpc unknown application failure", probeErr: status.Error(codes.Unknown, "the config fingerprints do not match")},
		{name: "plain failure", probeErr: errors.New("the context is not a proxy pass")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeConnectivityClock()
			c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
			var calls int32
			probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
				atomic.AddInt32(&calls, 1)
				return metav1.ProxyServiceInfo{}, tt.probeErr
			}

			for i := 0; i < 2; i++ {
				_, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
				if err == nil {
					t.Fatalf("call %d: GetOrProbe() error = nil, want %v", i, tt.probeErr)
				}
				if err.Error() != tt.probeErr.Error() {
					t.Fatalf("call %d: GetOrProbe() error = %v, want %v", i, err, tt.probeErr)
				}
				if origin.FromCache {
					t.Fatalf("call %d: GetOrProbe() answered from the cache, want a fresh probe", i)
				}
			}
			if got := c.entryCount(); got != 0 {
				t.Fatalf("the cache remembered %d caller failures, want 0", got)
			}
			if got := atomic.LoadInt32(&calls); got != 2 {
				t.Fatalf("the probe ran %d times, want 2", got)
			}
		})
	}
}

func Test_connectivityCache_GetOrProbe_ProbeObservesProbeTimeout(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.ProbeTimeout = 50 * time.Millisecond
	}))

	deadlineSeen := make(chan bool, 1)
	var calls int32
	observing := func(ctx context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		_, hasDeadline := ctx.Deadline()
		deadlineSeen <- hasDeadline
		<-ctx.Done()
		return metav1.ProxyServiceInfo{}, ctx.Err()
	}

	_, _, err := c.GetOrProbe(context.Background(), "key-a", "server-a", observing)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GetOrProbe() error = %v, want context.DeadlineExceeded", err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times, want 1", got)
	}
	select {
	case hasDeadline := <-deadlineSeen:
		if !hasDeadline {
			t.Fatal("the probe received a context without a deadline")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the probe did not start")
	}
}

func Test_connectivityCache_GetOrProbe_BoundsProbeThatIgnoresContext(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.ProbeTimeout = 50 * time.Millisecond
		s.MaxConcurrency = 1
		s.FailureTTL = 2 * time.Second
	}))

	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseProbe)

	probeReturned := make(chan struct{})
	var probeReturnedOnce sync.Once
	var calls int32
	stuck := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		<-release
		probeReturnedOnce.Do(func() { close(probeReturned) })
		return metav1.ProxyServiceInfo{ServerName: "late"}, nil
	}

	type probeOutcome struct {
		origin Provenance
		err    error
	}
	done := make(chan probeOutcome, 1)
	go func() {
		_, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", stuck)
		done <- probeOutcome{origin: origin, err: err}
	}()

	select {
	case got := <-done:
		if !errors.Is(got.err, context.DeadlineExceeded) {
			t.Fatalf("GetOrProbe() error = %v, want context.DeadlineExceeded", got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GetOrProbe() waited for a probe that ignores its context")
	}

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times, want 1", got)
	}
	entry := c.rememberedEntry("key-a")
	if entry == nil || !errors.Is(entry.probeErr, context.DeadlineExceeded) {
		t.Fatalf("the cache remembered %+v, want the timeout as a transport failure", entry)
	}

	// A timed out probe must release its gate slot even though the probe
	// goroutine is still stuck.
	var otherCalls int32
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-b", "server-b", namedConnectivityProbe(&otherCalls, "other"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe(other target) error = %v, want the released gate slot", err)
	}
	if info.ServerName != "other" || origin.FromCache {
		t.Fatalf("GetOrProbe(other target) = (%+v, %+v), want a fresh probe", info, origin)
	}

	// The timeout is remembered as a failure, so a second call inside the
	// failure lifetime neither probes again nor waits for the stuck probe.
	_, secondOrigin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "second"),
	)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the cached GetOrProbe() error = %v, want the remembered timeout", err)
	}
	if !secondOrigin.FromCache {
		t.Fatalf("the cached GetOrProbe() origin = %+v, want a remembered failure", secondOrigin)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the cached GetOrProbe() ran the probe, calls = %d, want 1", got)
	}

	releaseProbe()
	select {
	case <-probeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the timed out probe did not finish after its release")
	}
}

func Test_connectivityCache_GetOrProbe_CallerCancellationIsNotRemembered(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.ProbeTimeout = 5 * time.Second
	}))

	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseProbe)

	started := make(chan struct{})
	var startedOnce sync.Once
	probeReturned := make(chan struct{})
	var probeReturnedOnce sync.Once
	var calls int32
	blocking := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		startedOnce.Do(func() { close(started) })
		<-release
		probeReturnedOnce.Do(func() { close(probeReturned) })
		return metav1.ProxyServiceInfo{ServerName: "canceled"}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() {
		_, _, err := c.GetOrProbe(ctx, "key-a", "server-a", blocking)
		firstDone <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe did not start")
	}

	cancel()
	select {
	case err := <-firstDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("GetOrProbe() error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GetOrProbe() waited for a canceled caller")
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache remembered %d answers of a canceled caller, want 0", got)
	}

	releaseProbe()
	select {
	case <-probeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the canceled probe did not finish after its release")
	}

	info, origin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "fresh"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe() after the caller cancellation error = %v", err)
	}
	if info.ServerName != "fresh" || origin.FromCache {
		t.Fatalf("GetOrProbe() after the caller cancellation = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_CallerDeadlineIsNotRemembered(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.ProbeTimeout = 5 * time.Second
	}))

	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseProbe)

	started := make(chan struct{})
	var startedOnce sync.Once
	probeReturned := make(chan struct{})
	var probeReturnedOnce sync.Once
	var calls int32
	blocking := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		startedOnce.Do(func() { close(started) })
		<-release
		probeReturnedOnce.Do(func() { close(probeReturned) })
		return metav1.ProxyServiceInfo{ServerName: "late"}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	firstDone := make(chan error, 1)
	go func() {
		_, _, err := c.GetOrProbe(ctx, "key-a", "server-a", blocking)
		firstDone <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe did not start")
	}

	select {
	case err := <-firstDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("GetOrProbe() error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GetOrProbe() waited for a caller whose deadline expired")
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache remembered %d answers of a caller deadline, want 0", got)
	}

	releaseProbe()
	select {
	case <-probeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the caller deadline probe did not finish after its release")
	}

	info, origin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "fresh"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe() after the caller deadline error = %v", err)
	}
	if info.ServerName != "fresh" || origin.FromCache {
		t.Fatalf("GetOrProbe() after the caller deadline = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_DisabledCacheBoundsProbeWithTimeout(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.Enabled = false
		s.ProbeTimeout = 50 * time.Millisecond
		s.MaxConcurrency = 1
	}))

	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseProbe := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseProbe)

	probeReturned := make(chan struct{})
	var probeReturnedOnce sync.Once
	var calls int32
	stuck := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		<-release
		probeReturnedOnce.Do(func() { close(probeReturned) })
		return metav1.ProxyServiceInfo{ServerName: "late"}, nil
	}

	done := make(chan error, 1)
	go func() {
		_, _, err := c.GetOrProbe(context.Background(), "key-a", "server-a", stuck)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("GetOrProbe() error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GetOrProbe() waited for a disabled cache probe that ignores its context")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times, want 1", got)
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the disabled cache remembered %d answers, want 0", got)
	}

	// A timed out probe must release its gate slot even without the cache.
	var otherCalls int32
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-b", "server-b", namedConnectivityProbe(&otherCalls, "other"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe(other target) error = %v, want the released gate slot", err)
	}
	if info.ServerName != "other" || origin.FromCache {
		t.Fatalf("GetOrProbe(other target) = (%+v, %+v), want a fresh probe", info, origin)
	}

	releaseProbe()
	select {
	case <-probeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the timed out probe did not finish after its release")
	}
}

func Test_connectivityCache_GetOrProbe_PropagatesProbePanic(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.MaxConcurrency = 1
	}))

	probePanic := errors.New("probe exploded")
	var calls int32
	panicking := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		panic(probePanic)
	}

	func() {
		defer func() {
			recovered := recover()
			if recovered == nil {
				t.Fatal("GetOrProbe() did not propagate the probe panic")
			}
			err, ok := recovered.(error)
			if !ok || !errors.Is(err, probePanic) {
				t.Fatalf("GetOrProbe() recovered %v, want the probe panic", recovered)
			}
		}()
		_, _, _ = c.GetOrProbe(context.Background(), "key-a", "server-a", panicking)
	}()

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times, want 1", got)
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache remembered %d answers after a probe panic, want 0", got)
	}

	// The panic must release the gate slot and leave no stuck flight behind.
	var otherCalls int32
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-b", "server-b", namedConnectivityProbe(&otherCalls, "other"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe(other target) error = %v, want the released gate slot", err)
	}
	if info.ServerName != "other" || origin.FromCache {
		t.Fatalf("GetOrProbe(other target) = (%+v, %+v), want a fresh probe", info, origin)
	}
	info, origin, err = c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "after"),
	)
	if err != nil {
		t.Fatalf("GetOrProbe() after the probe panic error = %v", err)
	}
	if info.ServerName != "after" || origin.FromCache {
		t.Fatalf("GetOrProbe() after the probe panic = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_ServesStaleAnswerWhenGateRefuses(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.StaleTolerance = 60 * time.Second
		s.MinInterval = 30 * time.Second
	}))
	start := clock.Now()

	var calls int32
	info, _, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "first"),
	)
	if err != nil {
		t.Fatalf("the first GetOrProbe() error = %v", err)
	}
	if info.ServerName != "first" {
		t.Fatalf("the first GetOrProbe() answered %q, want %q", info.ServerName, "first")
	}

	// The answer left its fresh lifetime, but the minimum interval refuses the
	// probe and the tolerance window still holds the old answer.
	clock.Advance(11 * time.Second)
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "second"),
	)
	if err != nil {
		t.Fatalf("the refused GetOrProbe() error = %v", err)
	}
	if info.ServerName != "first" {
		t.Fatalf("the refused GetOrProbe() answered %q, want the tolerated %q", info.ServerName, "first")
	}
	if !origin.FromCache || !origin.Stale || !origin.CheckedAt.Equal(start) {
		t.Fatalf("the refused GetOrProbe() origin = %+v, want a stale answer probed at %s", origin, start)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times while the gate refused, want 1", got)
	}
}

func Test_connectivityCache_GetOrProbe_DropsAnswerOutsideTolerance(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.StaleTolerance = 5 * time.Second
		s.MinInterval = 30 * time.Second
	}))
	var calls int32
	if _, _, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "first"),
	); err != nil {
		t.Fatalf("the first GetOrProbe() error = %v", err)
	}

	clock.Advance(11 * time.Second)
	_, _, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "second"),
	)
	if !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("GetOrProbe() error = %v, want ErrProbeThrottled", err)
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache kept %d answers outside their tolerance window, want 0", got)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times while the gate refused, want 1", got)
	}
}

func Test_connectivityCache_GetOrProbe_ThrottlesWithoutToleratedAnswer(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.MinInterval = 30 * time.Second
	}))
	firstErr := errors.New("the context is not a proxy pass")

	var calls int32
	probe := func(name string) ConnectivityProbe {
		return namedConnectivityProbe(&calls, name)
	}
	_, _, err := c.GetOrProbe(context.Background(), "key-a", "server-a", func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		return metav1.ProxyServiceInfo{}, firstErr
	})
	if err == nil || err.Error() != firstErr.Error() {
		t.Fatalf("the first GetOrProbe() error = %v, want %v", err, firstErr)
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache remembered %d answers of a caller failure, want 0", got)
	}

	clock.Advance(5 * time.Second)
	_, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe("second"))
	if !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("the refused GetOrProbe() error = %v, want ErrProbeThrottled", err)
	}
	if origin != (Provenance{}) {
		t.Fatalf("the refused GetOrProbe() origin = %+v, want the zero provenance", origin)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times while the gate refused, want 1", got)
	}

	clock.Advance(25 * time.Second)
	info, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe("third"))
	if err != nil {
		t.Fatalf("the allowed GetOrProbe() error = %v", err)
	}
	if info.ServerName != "third" || origin.FromCache {
		t.Fatalf("the allowed GetOrProbe() = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times after the interval, want 2", got)
	}
}

func Test_connectivityCache_GetOrProbe_BoundsConcurrentProbes(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.MaxConcurrency = 2
	}))

	started := make(chan string, 2)
	release := make(chan struct{})
	probe := func(name string) ConnectivityProbe {
		return func(context.Context) (metav1.ProxyServiceInfo, error) {
			started <- name
			<-release
			return metav1.ProxyServiceInfo{ServerName: name}, nil
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, key := range []string{"key-a", "key-b"} {
		wg.Add(1)
		go func(index int, key string) {
			defer wg.Done()
			_, _, errs[index] = c.GetOrProbe(context.Background(), key, "server-a", probe(key))
		}(i, key)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the running probes did not start")
		}
	}

	var rejectedCalls int32
	_, _, err := c.GetOrProbe(context.Background(), "key-c", "server-a", func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&rejectedCalls, 1)
		return metav1.ProxyServiceInfo{}, nil
	})
	if !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("GetOrProbe() error = %v, want ErrProbeThrottled", err)
	}
	if got := atomic.LoadInt32(&rejectedCalls); got != 0 {
		t.Fatalf("the rejected probe ran %d times, want 0", got)
	}

	close(release)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("the running probe %d error = %v", i, err)
		}
	}
}

func Test_connectivityCache_GetOrProbe_SharesOneProbeAmongCallers(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.MaxConcurrency = 8
	}))

	var calls int32
	probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		time.Sleep(10 * time.Millisecond)
		return metav1.ProxyServiceInfo{ServerName: "shared"}, nil
	}

	const callers = 8
	begin := make(chan struct{})
	results := make([]metav1.ProxyServiceInfo, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-begin
			results[index], _, errs[index] = c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
		}(i)
	}
	close(begin)
	wg.Wait()

	for i := 0; i < callers; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d GetOrProbe() error = %v", i, errs[i])
		}
		if results[i].ServerName != "shared" {
			t.Fatalf("caller %d GetOrProbe() answered %q, want %q", i, results[i].ServerName, "shared")
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times for %d callers, want 1", got, callers)
	}
	if got := c.entryCount(); got != 1 {
		t.Fatalf("the cache remembered %d answers, want 1", got)
	}
}

func Test_connectivityCache_GetOrProbe_EvictsLeastRecentlyUsedAnswer(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = time.Minute
		s.MaxEntries = 2
	}))
	var calls int32

	for _, name := range []string{"a", "b"} {
		if _, _, err := c.GetOrProbe(
			context.Background(), "key-"+name, "server-a", namedConnectivityProbe(&calls, name),
		); err != nil {
			t.Fatalf("GetOrProbe(%s) error = %v", name, err)
		}
	}
	// Touching "a" makes "b" the least recently used answer.
	if _, _, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "a-again"),
	); err != nil {
		t.Fatalf("GetOrProbe(key-a) error = %v", err)
	}
	if _, _, err := c.GetOrProbe(
		context.Background(), "key-c", "server-a", namedConnectivityProbe(&calls, "c"),
	); err != nil {
		t.Fatalf("GetOrProbe(key-c) error = %v", err)
	}

	if got := c.entryCount(); got != 2 {
		t.Fatalf("the cache remembered %d answers, want the capacity 2", got)
	}
	if _, ok := c.Peek("key-a"); !ok {
		t.Fatal("the recently used answer key-a was evicted")
	}
	if _, ok := c.Peek("key-b"); ok {
		t.Fatal("the least recently used answer key-b was kept")
	}
	if _, ok := c.Peek("key-c"); !ok {
		t.Fatal("the newly remembered answer key-c is missing")
	}
}

func Test_connectivityCache_InvalidateServer_DropsOnlyTheWrittenServer(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	var calls int32

	for key, serverKey := range map[string]string{
		"key-a1": "server-a",
		"key-a2": "server-a",
		"key-b1": "server-b",
	} {
		if _, _, err := c.GetOrProbe(
			context.Background(), key, serverKey, namedConnectivityProbe(&calls, key),
		); err != nil {
			t.Fatalf("GetOrProbe(%s) error = %v", key, err)
		}
	}
	if got := c.entryCount(); got != 3 {
		t.Fatalf("the cache remembered %d answers, want 3", got)
	}

	c.InvalidateServer("server-a")
	if got := c.entryCount(); got != 1 {
		t.Fatalf("InvalidateServer() left %d answers, want 1", got)
	}
	if _, ok := c.Peek("key-a1"); ok {
		t.Fatal("InvalidateServer() kept the answer key-a1")
	}
	if _, ok := c.Peek("key-a2"); ok {
		t.Fatal("InvalidateServer() kept the answer key-a2")
	}
	if _, ok := c.Peek("key-b1"); !ok {
		t.Fatal("InvalidateServer() dropped the answer of another server")
	}

	c.InvalidateServer("")
	if got := c.entryCount(); got != 1 {
		t.Fatalf("InvalidateServer(\"\") changed the answers to %d, want 1", got)
	}
}

func Test_connectivityCache_InvalidateServer_DropsInFlightAnswer(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	key := ConnectivityKey(1, 2, "web-a", "nginx.conf", []int{0})
	serverKey := ConnectivityServerKey(1, 2, "web-a")

	type probeResult struct {
		info   metav1.ProxyServiceInfo
		origin Provenance
		err    error
	}
	started := make(chan struct{})
	release := make(chan struct{})
	oldDone := make(chan probeResult, 1)
	go func() {
		info, origin, err := c.GetOrProbe(context.Background(), key, serverKey, func(context.Context) (metav1.ProxyServiceInfo, error) {
			close(started)
			<-release
			return metav1.ProxyServiceInfo{ServerName: "old"}, nil
		})
		oldDone <- probeResult{info: info, origin: origin, err: err}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the old probe did not start")
	}

	c.InvalidateServer(serverKey)

	var calls int32
	newDone := make(chan probeResult, 1)
	go func() {
		info, origin, err := c.GetOrProbe(context.Background(), key, serverKey, namedConnectivityProbe(&calls, "new"))
		newDone <- probeResult{info: info, origin: origin, err: err}
	}()

	var fresh probeResult
	select {
	case fresh = <-newDone:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the call after the write waited for the invalidated flight")
	}
	if fresh.err != nil {
		t.Fatalf("the call after the write error = %v", fresh.err)
	}
	if fresh.info.ServerName != "new" || fresh.origin.FromCache {
		t.Fatalf("the call after the write = (%+v, %+v), want a fresh probe", fresh.info, fresh.origin)
	}

	// Let the old probe finish after the new answer was remembered; its
	// answer must not overwrite the new one.
	close(release)
	select {
	case old := <-oldDone:
		if old.err != nil {
			t.Fatalf("the old call error = %v", old.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the old probe did not finish")
	}

	info, ok := c.Peek(key)
	if !ok {
		t.Fatal("Peek() found no answer after the in-flight probe finished")
	}
	if info.ServerName != "new" {
		t.Fatalf("Peek() answered %q, want the answer of the probe after the write", info.ServerName)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe after the write ran %d times, want 1", got)
	}
}

func Test_connectivityCache_GetOrProbe_RetryJoinsTheNewFlight(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	key := ConnectivityKey(1, 2, "web-a", "nginx.conf", []int{0})
	serverKey := ConnectivityServerKey(1, 2, "web-a")

	type probeResult struct {
		info   metav1.ProxyServiceInfo
		origin Provenance
		err    error
	}

	oldStarted := make(chan struct{})
	oldReturned := make(chan struct{})
	releaseOld := make(chan struct{})
	oldDone := make(chan probeResult, 1)
	go func() {
		info, origin, err := c.GetOrProbe(context.Background(), key, serverKey, func(context.Context) (metav1.ProxyServiceInfo, error) {
			close(oldStarted)
			<-releaseOld
			close(oldReturned)
			return metav1.ProxyServiceInfo{ServerName: "old"}, nil
		})
		oldDone <- probeResult{info: info, origin: origin, err: err}
	}()
	select {
	case <-oldStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the old probe did not start")
	}

	c.InvalidateServer(serverKey)

	newStarted := make(chan struct{})
	releaseNew := make(chan struct{})
	var newCalls int32
	newProbe := func(context.Context) (metav1.ProxyServiceInfo, error) {
		if atomic.AddInt32(&newCalls, 1) == 1 {
			close(newStarted)
		}
		<-releaseNew
		return metav1.ProxyServiceInfo{ServerName: "new"}, nil
	}
	newDone := make(chan probeResult, 1)
	go func() {
		info, origin, err := c.GetOrProbe(context.Background(), key, serverKey, newProbe)
		newDone <- probeResult{info: info, origin: origin, err: err}
	}()
	select {
	case <-newStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe after the write did not start")
	}

	// Let the invalidated flight finish while the fresh flight still runs.
	// The old call retries and must join the fresh flight instead of starting
	// another probe.
	close(releaseOld)
	select {
	case <-oldReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("the old probe did not return")
	}
	time.Sleep(200 * time.Millisecond)
	if got := atomic.LoadInt32(&newCalls); got != 1 {
		close(releaseNew)
		t.Fatalf("the probe after the write started %d times while the fresh flight ran, want 1", got)
	}
	close(releaseNew)

	for _, tc := range []struct {
		name string
		done chan probeResult
	}{
		{name: "old", done: oldDone},
		{name: "new", done: newDone},
	} {
		var got probeResult
		select {
		case got = <-tc.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("the %s caller did not finish", tc.name)
		}
		if got.err != nil {
			t.Fatalf("the %s caller error = %v", tc.name, got.err)
		}
		if got.info.ServerName != "new" {
			t.Fatalf("the %s caller answered %q, want %q", tc.name, got.info.ServerName, "new")
		}
	}
	if got := atomic.LoadInt32(&newCalls); got != 1 {
		t.Fatalf("the probe after the write ran %d times, want 1", got)
	}
}

func Test_connectivityCache_InvalidateServer_ClearsProbeGateOfWrittenServer(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = 10 * time.Second
		s.StaleTolerance = time.Second
		s.MinInterval = 30 * time.Second
	}))
	keyA := ConnectivityKey(1, 2, "web-a", "nginx.conf", []int{0})
	serverA := ConnectivityServerKey(1, 2, "web-a")
	keyB := ConnectivityKey(1, 2, "web-b", "nginx.conf", []int{0})
	serverB := ConnectivityServerKey(1, 2, "web-b")

	var callsA, callsB int32
	if _, _, err := c.GetOrProbe(context.Background(), keyA, serverA, namedConnectivityProbe(&callsA, "a-old")); err != nil {
		t.Fatalf("GetOrProbe(web-a) error = %v", err)
	}
	if _, _, err := c.GetOrProbe(context.Background(), keyB, serverB, namedConnectivityProbe(&callsB, "b-old")); err != nil {
		t.Fatalf("GetOrProbe(web-b) error = %v", err)
	}

	// Both answers left their tolerance window while the gate still holds
	// the interval of the last probe.
	clock.Advance(11 * time.Second)
	c.InvalidateServer(serverA)

	info, origin, err := c.GetOrProbe(context.Background(), keyA, serverA, namedConnectivityProbe(&callsA, "a-new"))
	if err != nil {
		t.Fatalf("GetOrProbe(web-a) after the write error = %v, want an immediate probe", err)
	}
	if info.ServerName != "a-new" || origin.FromCache {
		t.Fatalf("GetOrProbe(web-a) after the write = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&callsA); got != 2 {
		t.Fatalf("the probe of web-a ran %d times, want 2", got)
	}

	// The gate of an untouched server still remembers its last probe.
	if _, _, err = c.GetOrProbe(context.Background(), keyB, serverB, namedConnectivityProbe(&callsB, "b-new")); !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("GetOrProbe(web-b) error = %v, want ErrProbeThrottled", err)
	}
	if got := atomic.LoadInt32(&callsB); got != 1 {
		t.Fatalf("the probe of web-b ran %d times, want 1", got)
	}
}

func Test_connectivityCache_Peek_ReadsRememberedAnswersWithoutProbing(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, nil))
	var calls int32

	if _, ok := c.Peek("key-a"); ok {
		t.Fatal("Peek() answered an unknown proxied service")
	}
	if _, _, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a", namedConnectivityProbe(&calls, "ready"),
	); err != nil {
		t.Fatalf("GetOrProbe(key-a) error = %v", err)
	}
	info, ok := c.Peek("key-a")
	if !ok || info.ServerName != "ready" {
		t.Fatalf("Peek(key-a) = (%+v, %t), want the remembered answer", info, ok)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("Peek() ran the probe %d times, want the probe of GetOrProbe only", got)
	}

	// A remembered failure is no answer for the service list.
	failing := func(context.Context) (metav1.ProxyServiceInfo, error) {
		atomic.AddInt32(&calls, 1)
		return metav1.ProxyServiceInfo{}, fmt.Errorf("dial tcp: %w", context.DeadlineExceeded)
	}
	if _, _, err := c.GetOrProbe(context.Background(), "key-b", "server-a", failing); err == nil {
		t.Fatal("GetOrProbe(key-b) error = nil, want the transport failure")
	}
	if _, ok := c.Peek("key-b"); ok {
		t.Fatal("Peek() answered a remembered failure")
	}

	// Answers outside their tolerance window are dropped lazily.
	clock.Advance(21 * time.Second)
	if _, ok := c.Peek("key-a"); ok {
		t.Fatal("Peek() answered an expired answer")
	}
	if _, ok := c.Peek("key-b"); ok {
		t.Fatal("Peek() answered an expired failure")
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the cache kept %d expired answers, want 0", got)
	}
}

func Test_connectivityCache_GetOrProbe_DisabledCacheStillAppliesGate(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.Enabled = false
		s.MinInterval = 10 * time.Second
	}))
	var calls int32
	probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
		count := atomic.AddInt32(&calls, 1)
		return metav1.ProxyServiceInfo{ServerName: fmt.Sprintf("probe-%d", count)}, nil
	}

	info, origin, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
	if err != nil {
		t.Fatalf("the first GetOrProbe() error = %v", err)
	}
	if info.ServerName != "probe-1" || origin.FromCache || !origin.CheckedAt.Equal(clock.Now()) {
		t.Fatalf("the first GetOrProbe() = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := c.entryCount(); got != 0 {
		t.Fatalf("the disabled cache remembered %d answers, want 0", got)
	}
	if _, ok := c.Peek("key-a"); ok {
		t.Fatal("Peek() answered while the cache is disabled")
	}

	clock.Advance(5 * time.Second)
	if _, _, err = c.GetOrProbe(context.Background(), "key-a", "server-a", probe); !code.IsCode(err, code.ErrProbeThrottled) {
		t.Fatalf("the refused GetOrProbe() error = %v, want ErrProbeThrottled", err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("the probe ran %d times while the gate refused, want 1", got)
	}

	clock.Advance(5 * time.Second)
	info, origin, err = c.GetOrProbe(context.Background(), "key-a", "server-a", probe)
	if err != nil {
		t.Fatalf("the allowed GetOrProbe() error = %v", err)
	}
	if info.ServerName != "probe-2" || origin.FromCache {
		t.Fatalf("the allowed GetOrProbe() = (%+v, %+v), want a fresh probe", info, origin)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the probe ran %d times after the interval, want 2", got)
	}
}

func Test_connectivityCache_SweepOnce_RefreshesHotExpiredAnswersWithinLimit(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.HotWindow = 5 * time.Minute
		s.MaxRefreshPerTick = 2
		s.MaxConcurrency = 8
	}))

	var mu sync.Mutex
	calls := make(map[string]int)
	probe := func(name string) ConnectivityProbe {
		return func(context.Context) (metav1.ProxyServiceInfo, error) {
			mu.Lock()
			calls[name]++
			mu.Unlock()
			return metav1.ProxyServiceInfo{ServerName: name}, nil
		}
	}

	for _, name := range []string{"k1", "k2", "k3", "k4"} {
		if _, _, err := c.GetOrProbe(context.Background(), name, "server-a", probe(name)); err != nil {
			t.Fatalf("GetOrProbe(%s) error = %v", name, err)
		}
	}
	clock.Advance(11 * time.Second)

	c.sweepOnce()
	c.sweepWG.Wait()

	mu.Lock()
	defer mu.Unlock()
	refreshed := make([]string, 0, 2)
	for name, count := range calls {
		switch count {
		case 1:
		case 2:
			refreshed = append(refreshed, name)
		default:
			t.Fatalf("the probe of %s ran %d times, want 1 or 2", name, count)
		}
	}
	slices.Sort(refreshed)
	if !slices.Equal(refreshed, []string{"k3", "k4"}) {
		t.Fatalf("sweepOnce() refreshed %v, want the two most recent answers [k3 k4]", refreshed)
	}
	for _, name := range refreshed {
		entry := c.rememberedEntry(name)
		if entry == nil {
			t.Fatalf("sweepOnce() dropped the answer of %s", name)
		}
		if !entry.freshTill.After(clock.Now()) {
			t.Fatalf("sweepOnce() left %s expired: fresh till %s, now %s", name, entry.freshTill, clock.Now())
		}
	}
}

func Test_connectivityCache_SweepOnce_SkipsAnswersNobodyAskedAbout(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = 3 * time.Second
		s.HotWindow = 10 * time.Second
	}))
	calls := make(map[string]int)
	var mu sync.Mutex
	probe := func(name string) ConnectivityProbe {
		return func(context.Context) (metav1.ProxyServiceInfo, error) {
			mu.Lock()
			calls[name]++
			mu.Unlock()
			return metav1.ProxyServiceInfo{ServerName: name}, nil
		}
	}

	// "cold" was probed at the start and nobody asked for it again.
	if _, _, err := c.GetOrProbe(context.Background(), "cold", "server-a", probe("cold")); err != nil {
		t.Fatalf("GetOrProbe(cold) error = %v", err)
	}
	clock.Advance(8 * time.Second)
	// "hot" was probed a moment ago, so the sweep keeps it fresh.
	if _, _, err := c.GetOrProbe(context.Background(), "hot", "server-a", probe("hot")); err != nil {
		t.Fatalf("GetOrProbe(hot) error = %v", err)
	}
	// At the twelfth second both answers left their fresh window: "cold" was
	// last read twelve seconds ago, "hot" four seconds ago.
	clock.Advance(4 * time.Second)

	c.sweepOnce()
	c.sweepWG.Wait()

	mu.Lock()
	defer mu.Unlock()
	if calls["cold"] != 1 {
		t.Fatalf("sweepOnce() probed the cold answer %d times, want 1", calls["cold"])
	}
	if calls["hot"] != 2 {
		t.Fatalf("sweepOnce() probed the hot answer %d times, want 2", calls["hot"])
	}
}

func Test_connectivityCache_SweepOnce_DoesNotKeepColdAnswersHot(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newTestConnectivityCache(t, connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SuccessTTL = 3 * time.Second
		s.HotWindow = 10 * time.Second
		s.StaleTolerance = time.Minute
	}))
	start := clock.Now()
	var calls int32
	probe := func(context.Context) (metav1.ProxyServiceInfo, error) {
		count := atomic.AddInt32(&calls, 1)
		return metav1.ProxyServiceInfo{ServerName: fmt.Sprintf("probe-%d", count)}, nil
	}

	if _, _, err := c.GetOrProbe(context.Background(), "key-a", "server-a", probe); err != nil {
		t.Fatalf("GetOrProbe() error = %v", err)
	}

	// The first sweep refreshes the still hot answer in the background; the
	// refresh must not count as a caller access.
	clock.Advance(4 * time.Second)
	c.sweepOnce()
	c.sweepWG.Wait()
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the first sweep ran the probe %d times, want 2", got)
	}
	entry := c.rememberedEntry("key-a")
	if entry == nil {
		t.Fatal("the first sweep dropped the answer of key-a")
	}
	if !entry.lastAccess.Equal(start) {
		t.Fatalf("the first sweep moved lastAccess to %s, want the caller access at %s", entry.lastAccess, start)
	}

	// Thirteen seconds after the only caller read, the answer is cold and its
	// refresh has expired: the sweep must leave it alone.
	clock.Advance(9 * time.Second)
	c.sweepOnce()
	c.sweepWG.Wait()
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("the second sweep probed the cold answer, want %d calls", got)
	}

	// A caller read makes the answer hot again and the sweep keeps it fresh.
	if _, ok := c.Peek("key-a"); !ok {
		t.Fatal("Peek() lost the answer inside its tolerance window")
	}
	c.sweepOnce()
	c.sweepWG.Wait()
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("the sweep after the caller read ran the probe %d times, want 3", got)
	}
}

func Test_connectivityCache_Close_StopsTheSweep(t *testing.T) {
	clock := newFakeConnectivityClock()
	c := newConnectivityCache(connectivityTestSettings(clock, func(s *ConnectivitySettings) {
		s.SweepInterval = 5 * time.Millisecond
	}))

	c.Close()
	select {
	case <-c.doneCh:
	default:
		t.Fatal("Close() returned while the sweep goroutine still runs")
	}
	c.Close()
}

func Test_connectivityCache_NilCachePassesThrough(t *testing.T) {
	var c *connectivityCache
	info, origin, err := c.GetOrProbe(
		context.Background(), "key-a", "server-a",
		func(context.Context) (metav1.ProxyServiceInfo, error) {
			return metav1.ProxyServiceInfo{ServerName: "direct"}, nil
		},
	)
	if err != nil {
		t.Fatalf("GetOrProbe() error = %v", err)
	}
	if info.ServerName != "direct" || origin.FromCache || origin.CheckedAt.IsZero() {
		t.Fatalf("GetOrProbe() = (%+v, %+v), want a direct probe", info, origin)
	}
	if _, ok := c.Peek("key-a"); ok {
		t.Fatal("Peek() answered on a nil cache")
	}
	c.InvalidateServer("server-a")
	c.Close()
	if got := c.entryCount(); got != 0 {
		t.Fatalf("entryCount() = %d on a nil cache, want 0", got)
	}
}

func Test_ConnectivityKeyAndServerKey(t *testing.T) {
	if got := ConnectivityKey(1, 2, "web-a", "C:\\config_test\\nginx.conf", []int{0, 1, 2}); got != "1|2|web-a|C:\\config_test\\nginx.conf|0.1.2" {
		t.Fatalf("ConnectivityKey() = %q, want the dotted position path", got)
	}
	if got := ConnectivityKey(1, 2, "web-a", "C:\\config_test\\nginx.conf", nil); got != "1|2|web-a|C:\\config_test\\nginx.conf|" {
		t.Fatalf("ConnectivityKey() = %q, want an empty position path", got)
	}
	if got := ConnectivityServerKey(1, 2, "web-a"); got != "1|2|web-a" {
		t.Fatalf("ConnectivityServerKey() = %q, want the server key", got)
	}
}
