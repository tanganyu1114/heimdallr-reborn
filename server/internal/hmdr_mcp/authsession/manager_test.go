package authsession

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// fakeClock is a controllable clock for the expiry tests.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// Now returns the current fake time.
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

// TestBeginAuthorizationReusesAndIsolates checks that one session keeps a
// single pending transaction while different sessions stay independent.
func TestBeginAuthorizationReusesAndIsolates(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	manager := NewManager(Settings{
		PendingTTL: 5 * time.Minute,
		Now:        clock.Now,
	})

	first, created := manager.BeginAuthorization("session-a", "group_get")
	if !created || first.EID == "" {
		t.Fatalf("BeginAuthorization() = (%+v, %t), want a created pending with an eid", first, created)
	}
	if first.SessionID != "session-a" || first.ToolName != "group_get" {
		t.Fatalf("unexpected pending: %+v", first)
	}

	reused, created := manager.BeginAuthorization("session-a", "host_list")
	if created || reused.EID != first.EID {
		t.Fatalf("BeginAuthorization() reused = (%+v, %t), want eid %q reused", reused, created, first.EID)
	}

	other, created := manager.BeginAuthorization("session-b", "group_get")
	if !created || other.EID == "" || other.EID == first.EID {
		t.Fatalf("BeginAuthorization() other = (%+v, %t), want a distinct eid", other, created)
	}

	if _, ok := manager.Pending(first.EID); !ok {
		t.Fatal("the pending of session-a must be visible")
	}
	if _, ok := manager.Pending(other.EID); !ok {
		t.Fatal("the pending of session-b must be visible")
	}

	if empty, created := manager.BeginAuthorization("", "group_get"); created || empty.EID != "" {
		t.Fatalf("BeginAuthorization() with an empty session = (%+v, %t), want zero pending", empty, created)
	}
}

// TestPendingExpiry checks the pending lifetime and the lazy cleanup.
func TestPendingExpiry(t *testing.T) {
	clock := &fakeClock{now: time.Unix(2000, 0)}
	manager := NewManager(Settings{
		PendingTTL: time.Minute,
		SessionTTL: time.Hour,
		Now:        clock.Now,
	})

	pending, created := manager.BeginAuthorization("session-a", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}

	clock.Advance(59 * time.Second)
	if _, ok := manager.Pending(pending.EID); !ok {
		t.Fatal("the pending must stay visible before its expiry")
	}

	clock.Advance(2 * time.Second)
	if _, ok := manager.Pending(pending.EID); ok {
		t.Fatal("the pending must expire after its TTL")
	}

	if _, err := manager.Bind(pending.EID, Credential{Token: "x-token"}); !errors.Is(err, ErrPendingNotFound) {
		t.Fatalf("Bind() error = %v, want ErrPendingNotFound", err)
	}

	fresh, created := manager.BeginAuthorization("session-a", "group_get")
	if !created || fresh.EID == pending.EID {
		t.Fatalf("BeginAuthorization() after expiry = (%+v, %t), want a new eid", fresh, created)
	}
}

// TestBindConsumesPendingAndComputesExpiry checks the single use of an
// elicitation id and the effective credential lifetime.
func TestBindConsumesPendingAndComputesExpiry(t *testing.T) {
	clock := &fakeClock{now: time.Unix(3000, 0)}
	manager := NewManager(Settings{
		PendingTTL: 5 * time.Minute,
		SessionTTL: 8 * time.Hour,
		Now:        clock.Now,
	})

	pending, _ := manager.BeginAuthorization("session-a", "group_get")

	if _, err := manager.Bind(pending.EID, Credential{Token: "   "}); !errors.Is(err, ErrPendingNotFound) {
		t.Fatalf("Bind() with a blank token error = %v, want ErrPendingNotFound", err)
	}

	apiExpiry := time.Unix(3000, 0).Add(2 * time.Hour)
	sessionID, err := manager.Bind(pending.EID, Credential{
		Token:             "secret-token",
		UserID:            7,
		UserName:          "alice",
		APITokenExpiresAt: apiExpiry,
	})
	if err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	if sessionID != "session-a" {
		t.Fatalf("Bind() session = %q, want \"session-a\"", sessionID)
	}

	if _, err := manager.Bind(pending.EID, Credential{Token: "another-token"}); !errors.Is(err, ErrPendingNotFound) {
		t.Fatalf("the second Bind() error = %v, want ErrPendingNotFound", err)
	}

	cred, ok := manager.Credential("session-a")
	if !ok {
		t.Fatal("Credential() must return the bound credential")
	}
	if cred.Token != "secret-token" || cred.UserID != 7 || cred.UserName != "alice" {
		t.Fatalf("unexpected credential fields: %+v", cred)
	}
	if !cred.BoundAt.Equal(time.Unix(3000, 0)) {
		t.Fatalf("BoundAt = %v, want %v", cred.BoundAt, time.Unix(3000, 0))
	}
	if !cred.ExpiresAt.Equal(apiExpiry) {
		t.Fatalf("ExpiresAt = %v, want the earlier API expiry %v", cred.ExpiresAt, apiExpiry)
	}

	// The session TTL wins when the API token would outlive it.
	second, _ := manager.BeginAuthorization("session-b", "group_get")
	longAPIExpiry := time.Unix(3000, 0).Add(48 * time.Hour)
	if _, err := manager.Bind(second.EID, Credential{
		Token:             "long-token",
		APITokenExpiresAt: longAPIExpiry,
	}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	cred, ok = manager.Credential("session-b")
	if !ok {
		t.Fatal("Credential() must return the bound credential")
	}
	wantExpiry := time.Unix(3000, 0).Add(8 * time.Hour)
	if !cred.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("ExpiresAt = %v, want the session TTL %v", cred.ExpiresAt, wantExpiry)
	}

	// A zero API expiry falls back to the session TTL.
	third, _ := manager.BeginAuthorization("session-c", "group_get")
	if _, err := manager.Bind(third.EID, Credential{Token: "no-expiry-token"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	cred, ok = manager.Credential("session-c")
	if !ok || !cred.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("Credential() = (%+v, %t), want expiry %v", cred, ok, wantExpiry)
	}
}

// TestCredentialExpiryAndClear checks the lazy session expiry and explicit
// clearing.
func TestCredentialExpiryAndClear(t *testing.T) {
	clock := &fakeClock{now: time.Unix(4000, 0)}
	manager := NewManager(Settings{
		SessionTTL: time.Hour,
		Now:        clock.Now,
	})

	pending, _ := manager.BeginAuthorization("session-a", "group_get")
	if _, err := manager.Bind(pending.EID, Credential{Token: "token-a"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}

	manager.Clear("session-a")
	if _, ok := manager.Credential("session-a"); ok {
		t.Fatal("Clear() must drop the session credential")
	}

	second, _ := manager.BeginAuthorization("session-a", "group_get")
	if _, err := manager.Bind(second.EID, Credential{Token: "token-b"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	clock.Advance(61 * time.Minute)
	if _, ok := manager.Credential("session-a"); ok {
		t.Fatal("Credential() must expire after the session TTL")
	}
}

// TestWaitCredential checks the immediate hit, the wake-up on Bind, the
// timeout and the context cancellation.
func TestWaitCredential(t *testing.T) {
	manager := NewManager(Settings{})

	if _, ok := manager.WaitCredential(context.Background(), "", time.Second); ok {
		t.Fatal("WaitCredential() must fail for an empty session")
	}
	if _, ok := manager.WaitCredential(context.Background(), "missing", 0); ok {
		t.Fatal("WaitCredential() with a non-positive timeout must check once and fail")
	}
	if _, ok := manager.WaitCredential(context.Background(), "missing", 20*time.Millisecond); ok {
		t.Fatal("WaitCredential() must time out without a credential")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := manager.WaitCredential(ctx, "missing", time.Second); ok {
		t.Fatal("WaitCredential() must stop on a cancelled context")
	}

	// Bind while WaitCredential is blocked.
	pending, _ := manager.BeginAuthorization("session-a", "group_get")
	result := make(chan Credential, 1)
	go func() {
		cred, ok := manager.WaitCredential(context.Background(), "session-a", time.Second)
		if ok {
			result <- cred
		} else {
			result <- Credential{}
		}
	}()
	time.Sleep(20 * time.Millisecond)
	if _, err := manager.Bind(pending.EID, Credential{Token: "woken-token"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	select {
	case cred := <-result:
		if cred.Token != "woken-token" {
			t.Fatalf("WaitCredential() token = %q, want \"woken-token\"", cred.Token)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitCredential() did not wake up on Bind()")
	}

	if cred, ok := manager.WaitCredential(context.Background(), "session-a", 0); !ok || cred.Token != "woken-token" {
		t.Fatalf("WaitCredential() immediate hit = (%+v, %t), want the bound credential", cred, ok)
	}
}

// TestCapacityEviction checks that both maps stay bounded.
func TestCapacityEviction(t *testing.T) {
	clock := &fakeClock{now: time.Unix(5000, 0)}
	manager := NewManager(Settings{
		PendingTTL:  time.Hour,
		SessionTTL:  time.Hour,
		MaxPending:  1,
		MaxSessions: 1,
		Now:         clock.Now,
	})

	first, _ := manager.BeginAuthorization("session-a", "group_get")
	clock.Advance(time.Second)
	second, _ := manager.BeginAuthorization("session-b", "group_get")

	if _, ok := manager.Pending(first.EID); ok {
		t.Fatal("the oldest pending transaction must be evicted at capacity")
	}
	if _, ok := manager.Pending(second.EID); !ok {
		t.Fatal("the newest pending transaction must survive")
	}

	if _, err := manager.Bind(second.EID, Credential{Token: "token-b"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	clock.Advance(time.Second)
	next, _ := manager.BeginAuthorization("session-c", "group_get")
	if _, err := manager.Bind(next.EID, Credential{Token: "token-c"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}

	if _, ok := manager.Credential("session-b"); ok {
		t.Fatal("the earliest bound session must be evicted at capacity")
	}
	if cred, ok := manager.Credential("session-c"); !ok || cred.Token != "token-c" {
		t.Fatalf("Credential() = (%+v, %t), want the newest session", cred, ok)
	}
}

// TestCancelAuthorizationAndClose checks the explicit cancellation and the
// shutdown cleanup.
func TestCancelAuthorizationAndClose(t *testing.T) {
	manager := NewManager(Settings{})

	pending, _ := manager.BeginAuthorization("session-a", "group_get")
	manager.CancelAuthorization(pending.EID)
	if _, ok := manager.Pending(pending.EID); ok {
		t.Fatal("CancelAuthorization() must drop the pending transaction")
	}

	bound, _ := manager.BeginAuthorization("session-b", "group_get")
	if _, err := manager.Bind(bound.EID, Credential{Token: "token-b"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}

	waiting, _ := manager.BeginAuthorization("session-c", "group_get")
	done := make(chan bool, 1)
	go func() {
		_, ok := manager.WaitCredential(context.Background(), "session-c", 5*time.Second)
		done <- ok
	}()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	manager.Close()
	manager.Close()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("Close() must wake the waiter without a credential")
		}
	case <-time.After(time.Second):
		t.Fatal("Close() did not wake the waiter")
	}
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Fatalf("Close() took %v to wake the waiter", elapsed)
	}
	if _, ok := manager.Pending(waiting.EID); ok {
		t.Fatal("Close() must drop every pending transaction")
	}
	if _, ok := manager.Credential("session-b"); ok {
		t.Fatal("Close() must drop every session credential")
	}

	// Every entry point stays closed after the shutdown.
	if pending, created := manager.BeginAuthorization("session-d", "group_get"); created || pending.EID != "" {
		t.Fatalf("BeginAuthorization() after Close() = (%+v, %t), want zero pending", pending, created)
	}
	if _, ok := manager.Pending(waiting.EID); ok {
		t.Fatal("Pending() after Close() must report nothing")
	}
	if _, ok := manager.Credential("session-b"); ok {
		t.Fatal("Credential() after Close() must report nothing")
	}
	if _, err := manager.Bind(waiting.EID, Credential{Token: "late-token"}); !errors.Is(err, ErrPendingNotFound) {
		t.Fatalf("Bind() after Close() error = %v, want ErrPendingNotFound", err)
	}
	closedAt := time.Now()
	if cred, ok := manager.WaitCredential(context.Background(), "session-c", 5*time.Second); ok || cred.Token != "" {
		t.Fatalf("WaitCredential() after Close() = (%+v, %t), want no credential", cred, ok)
	}
	if elapsed := time.Since(closedAt); elapsed > time.Second {
		t.Fatalf("WaitCredential() after Close() waited %v", elapsed)
	}
	manager.CancelAuthorization("missing")
	manager.Clear("session-b")
}

// TestBindTrimsTokenAndRejectsExpiredCredential checks the stored token is
// trimmed and a credential that is already expired is refused while the
// pending authorization stays alive for a retry.
func TestBindTrimsTokenAndRejectsExpiredCredential(t *testing.T) {
	clock := &fakeClock{now: time.Unix(6000, 0)}
	manager := NewManager(Settings{
		PendingTTL: 5 * time.Minute,
		SessionTTL: 8 * time.Hour,
		Now:        clock.Now,
	})

	pending, created := manager.BeginAuthorization("session-expired", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}

	for _, tc := range []struct {
		name      string
		expiresAt time.Time
	}{
		{name: "expiry equal to now", expiresAt: time.Unix(6000, 0)},
		{name: "expiry in the past", expiresAt: time.Unix(5999, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := manager.Bind(pending.EID, Credential{
				Token:             "expired-token",
				APITokenExpiresAt: tc.expiresAt,
			}); !errors.Is(err, ErrCredentialExpired) {
				t.Fatalf("Bind() error = %v, want ErrCredentialExpired", err)
			}
			if _, ok := manager.Credential("session-expired"); ok {
				t.Fatal("Bind() must not store an expired credential")
			}
			if _, ok := manager.Pending(pending.EID); !ok {
				t.Fatal("Bind() must keep the pending authorization for a retry")
			}
		})
	}

	sessionID, err := manager.Bind(pending.EID, Credential{
		Token:    "  trimmed-token  ",
		UserName: "alice",
	})
	if err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}
	if sessionID != "session-expired" {
		t.Fatalf("Bind() session = %q, want \"session-expired\"", sessionID)
	}
	cred, ok := manager.Credential("session-expired")
	if !ok {
		t.Fatal("Credential() must return the bound credential")
	}
	if cred.Token != "trimmed-token" {
		t.Fatalf("stored token = %q, want the trimmed token", cred.Token)
	}
	if _, ok := manager.Pending(pending.EID); ok {
		t.Fatal("the successful Bind() must consume the pending authorization")
	}
}

// TestWaitCredentialIsolatedBySession checks a bind only wakes the waiter of
// its own session.
func TestWaitCredentialIsolatedBySession(t *testing.T) {
	manager := NewManager(Settings{})

	pendingA, _ := manager.BeginAuthorization("session-wait-a", "group_get")
	pendingB, _ := manager.BeginAuthorization("session-wait-b", "group_get")

	type waitResult struct {
		cred Credential
		ok   bool
	}
	waiterA := make(chan waitResult, 1)
	waiterB := make(chan waitResult, 1)
	go func() {
		cred, ok := manager.WaitCredential(context.Background(), "session-wait-a", 5*time.Second)
		waiterA <- waitResult{cred: cred, ok: ok}
	}()
	go func() {
		cred, ok := manager.WaitCredential(context.Background(), "session-wait-b", 200*time.Millisecond)
		waiterB <- waitResult{cred: cred, ok: ok}
	}()
	time.Sleep(20 * time.Millisecond)

	if _, err := manager.Bind(pendingA.EID, Credential{Token: "token-a"}); err != nil {
		t.Fatalf("Bind() error = %v, want nil", err)
	}

	select {
	case result := <-waiterA:
		if !result.ok || result.cred.Token != "token-a" {
			t.Fatalf("waiter A = (%+v, %t), want token-a", result.cred, result.ok)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiter A did not wake up on Bind()")
	}

	select {
	case result := <-waiterB:
		if result.ok {
			t.Fatalf("waiter B = (%+v, %t), want no credential", result.cred, result.ok)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiter B did not stop at its timeout")
	}

	if _, ok := manager.Credential("session-wait-b"); ok {
		t.Fatal("the bind of session-wait-a must not bind session-wait-b")
	}
	if _, ok := manager.Pending(pendingB.EID); !ok {
		t.Fatal("the pending authorization of session-wait-b must stay alive")
	}
}

// TestManagerConcurrentSessionsStayIsolated checks concurrent bind and read
// operations keep every session bound to its own credential.
func TestManagerConcurrentSessionsStayIsolated(t *testing.T) {
	manager := NewManager(Settings{})

	const sessions = 16
	var wg sync.WaitGroup
	errs := make(chan error, sessions)
	for i := 0; i < sessions; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			sessionID := fmt.Sprintf("session-%d", index)
			wantToken := fmt.Sprintf("token-%d", index)
			pending, created := manager.BeginAuthorization(sessionID, "group_get")
			if !created {
				errs <- fmt.Errorf("session %s: BeginAuthorization() created = false", sessionID)
				return
			}
			bound, err := manager.Bind(pending.EID, Credential{Token: wantToken})
			if err != nil {
				errs <- fmt.Errorf("session %s: Bind() error = %v", sessionID, err)
				return
			}
			if bound != sessionID {
				errs <- fmt.Errorf("session %s: Bind() session = %q", sessionID, bound)
				return
			}
			cred, ok := manager.Credential(sessionID)
			if !ok || cred.Token != wantToken {
				errs <- fmt.Errorf("session %s: Credential() = (%+v, %t), want %q", sessionID, cred, ok, wantToken)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	for i := 0; i < sessions; i++ {
		sessionID := fmt.Sprintf("session-%d", i)
		wantToken := fmt.Sprintf("token-%d", i)
		cred, ok := manager.Credential(sessionID)
		if !ok || cred.Token != wantToken {
			t.Fatalf("final Credential(%q) = (%+v, %t), want %q", sessionID, cred, ok, wantToken)
		}
	}
}
