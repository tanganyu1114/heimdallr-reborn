// Package authsession keeps the short lived state of the elicitation based
// sign-in of the Heimdallr MCP service.
//
// The manager owns two in-memory associations: a pending authorization links a
// one-time elicitation identifier to the MCP session that asked for it, and a
// session credential links an MCP session to the Heimdallr token the user
// obtained by completing the authorization page. The token is never written to
// disk, a log line or a wire answer: it is handed to the request context of
// the caller it belongs to and nowhere else.
//
// TODO(lifecycle): the framework exposes no session close hook yet, so a
// credential only leaves memory through TTL expiry, capacity eviction, Clear
// after an invalid token, or Close on shutdown; drop it from the session close
// event once the SDK exposes one.
// TODO(affinity): the state is local to one process; a multi-replica deployment
// needs a shared store (for example Redis) or sticky routing by MCP session.
package authsession

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultPendingTTL is the lifetime of a pending authorization when the
	// settings leave it unset.
	DefaultPendingTTL = 5 * time.Minute

	// DefaultSessionTTL is the lifetime of a session credential when the
	// settings leave it unset.
	DefaultSessionTTL = 8 * time.Hour

	// DefaultMaxPending bounds the number of pending authorizations.
	DefaultMaxPending = 1024

	// DefaultMaxSessions bounds the number of bound sessions.
	DefaultMaxSessions = 1024
)

// ErrPendingNotFound reports an elicitation identifier that is unknown,
// expired or already consumed.
var ErrPendingNotFound = errors.New("authsession: pending authorization not found or expired")

// ErrCredentialExpired reports a credential whose own expiry is already in
// the past. The pending authorization is kept so the browser may retry the
// sign-in.
var ErrCredentialExpired = errors.New("authsession: credential is already expired")

// Settings are the construction input of a Manager.
type Settings struct {
	// PendingTTL is the lifetime of a pending authorization.
	PendingTTL time.Duration

	// SessionTTL caps the lifetime of a bound session credential. The
	// credential never outlives the Heimdallr token it carries either.
	SessionTTL time.Duration

	// MaxPending bounds the number of pending authorizations.
	MaxPending int

	// MaxSessions bounds the number of bound sessions.
	MaxSessions int

	// Now returns the current time. It exists for tests; nil picks time.Now.
	Now func() time.Time
}

// Pending is one authorization transaction created by BeginAuthorization.
type Pending struct {
	// EID is the one-time elicitation identifier carried in the authorize URL.
	EID string
	// SessionID is the MCP session that waits for the sign-in.
	SessionID string
	// ToolName is the tool call that triggered the sign-in.
	ToolName string
	// CreatedAt is the start of the transaction.
	CreatedAt time.Time
	// ExpiresAt is the end of the transaction.
	ExpiresAt time.Time
}

// Credential is the Heimdallr sign-in bound to one MCP session.
type Credential struct {
	// Token is the x-token of the Heimdallr API. It is never logged or
	// serialized by this package or its callers.
	Token string
	// UserID is the numeric identifier of the signed in user.
	UserID uint
	// UserName is the login name of the signed in user.
	UserName string
	// APITokenExpiresAt is the expiry of the Heimdallr token itself.
	APITokenExpiresAt time.Time
	// BoundAt is the instant the credential was bound to the session.
	BoundAt time.Time
	// ExpiresAt is the effective expiry of the session credential.
	ExpiresAt time.Time
}

// Manager owns the in-memory pending authorizations and session credentials.
type Manager struct {
	mu          sync.Mutex
	now         func() time.Time
	pendingTTL  time.Duration
	sessionTTL  time.Duration
	maxPending  int
	maxSessions int

	// closed marks the manager as shut down: every entry point refuses to
	// create, bind or read state once it is set.
	closed bool

	pending        map[string]Pending
	sessionPending map[string]string
	sessions       map[string]*sessionEntry
	waiters        map[string]map[chan struct{}]struct{}
}

// sessionEntry is the stored credential of one bound session.
type sessionEntry struct {
	credential Credential
}

// NewManager builds a manager from the settings, applying the defaults of
// every unset or invalid value.
func NewManager(settings Settings) *Manager {
	now := settings.Now
	if now == nil {
		now = time.Now
	}
	pendingTTL := settings.PendingTTL
	if pendingTTL <= 0 {
		pendingTTL = DefaultPendingTTL
	}
	sessionTTL := settings.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = DefaultSessionTTL
	}
	maxPending := settings.MaxPending
	if maxPending <= 0 {
		maxPending = DefaultMaxPending
	}
	maxSessions := settings.MaxSessions
	if maxSessions <= 0 {
		maxSessions = DefaultMaxSessions
	}
	return &Manager{
		now:            now,
		pendingTTL:     pendingTTL,
		sessionTTL:     sessionTTL,
		maxPending:     maxPending,
		maxSessions:    maxSessions,
		pending:        make(map[string]Pending),
		sessionPending: make(map[string]string),
		sessions:       make(map[string]*sessionEntry),
		waiters:        make(map[string]map[chan struct{}]struct{}),
	}
}

// BeginAuthorization returns an existing unexpired pending authorization of
// the session or creates a new one.
//
// The boolean reports whether a new pending transaction was created. A session
// without a usable identifier or a failing random source returns a zero
// Pending.
func (m *Manager) BeginAuthorization(sessionID, toolName string) (Pending, bool) {
	if sessionID == "" {
		return Pending{}, false
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return Pending{}, false
	}

	now := m.now()
	m.pruneLocked(now)

	if eid, ok := m.sessionPending[sessionID]; ok {
		if existing, found := m.pending[eid]; found && now.Before(existing.ExpiresAt) {
			return existing, false
		}
		delete(m.sessionPending, sessionID)
		delete(m.pending, eid)
	}

	eid, ok := newElicitationID()
	if !ok {
		return Pending{}, false
	}

	m.evictPendingLocked()
	if len(m.pending) >= m.maxPending {
		return Pending{}, false
	}

	pending := Pending{
		EID:       eid,
		SessionID: sessionID,
		ToolName:  toolName,
		CreatedAt: now,
		ExpiresAt: now.Add(m.pendingTTL),
	}
	m.pending[eid] = pending
	m.sessionPending[sessionID] = eid
	return pending, true
}

// Pending looks up an unexpired authorization transaction without consuming
// it.
func (m *Manager) Pending(eid string) (Pending, bool) {
	if eid == "" {
		return Pending{}, false
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return Pending{}, false
	}

	pending, ok := m.pending[eid]
	if !ok {
		return Pending{}, false
	}
	if !m.now().Before(pending.ExpiresAt) {
		delete(m.pending, eid)
		if m.sessionPending[pending.SessionID] == eid {
			delete(m.sessionPending, pending.SessionID)
		}
		return Pending{}, false
	}
	return pending, true
}

// CancelAuthorization drops a pending transaction.
func (m *Manager) CancelAuthorization(eid string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return
	}

	pending, ok := m.pending[eid]
	if !ok {
		return
	}
	delete(m.pending, eid)
	if m.sessionPending[pending.SessionID] == eid {
		delete(m.sessionPending, pending.SessionID)
	}
}

// Bind consumes a pending authorization and stores the credential under the
// session that created the pending transaction.
//
// The token is trimmed before it is stored. A credential whose own expiry is
// not in the future is refused with ErrCredentialExpired while the pending
// authorization stays alive for a retry.
func (m *Manager) Bind(eid string, cred Credential) (string, error) {
	cred.Token = strings.TrimSpace(cred.Token)
	if cred.Token == "" {
		return "", ErrPendingNotFound
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return "", ErrPendingNotFound
	}

	now := m.now()
	m.pruneLocked(now)

	pending, ok := m.pending[eid]
	if !ok || !now.Before(pending.ExpiresAt) {
		delete(m.pending, eid)
		if ok && m.sessionPending[pending.SessionID] == eid {
			delete(m.sessionPending, pending.SessionID)
		}
		return "", ErrPendingNotFound
	}

	expiresAt := now.Add(m.sessionTTL)
	if !cred.APITokenExpiresAt.IsZero() && cred.APITokenExpiresAt.Before(expiresAt) {
		expiresAt = cred.APITokenExpiresAt
	}
	if !now.Before(expiresAt) {
		return "", ErrCredentialExpired
	}

	delete(m.pending, eid)
	if m.sessionPending[pending.SessionID] == eid {
		delete(m.sessionPending, pending.SessionID)
	}

	cred.BoundAt = now
	cred.ExpiresAt = expiresAt

	if _, exists := m.sessions[pending.SessionID]; !exists && len(m.sessions) >= m.maxSessions {
		m.evictSessionLocked()
	}
	m.sessions[pending.SessionID] = &sessionEntry{credential: cred}

	m.notifyLocked(pending.SessionID)
	return pending.SessionID, nil
}

// Credential returns the unexpired session credential of the session.
func (m *Manager) Credential(sessionID string) (Credential, bool) {
	if sessionID == "" {
		return Credential{}, false
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return Credential{}, false
	}

	entry, ok := m.sessions[sessionID]
	if !ok {
		return Credential{}, false
	}
	if !m.now().Before(entry.credential.ExpiresAt) {
		delete(m.sessions, sessionID)
		return Credential{}, false
	}
	return entry.credential, true
}

// WaitCredential waits until the session receives a credential, the context
// is done or the timeout elapses. A non-positive timeout checks once.
func (m *Manager) WaitCredential(ctx context.Context, sessionID string, timeout time.Duration) (Credential, bool) {
	if sessionID == "" {
		return Credential{}, false
	}
	if cred, ok := m.Credential(sessionID); ok {
		return cred, true
	}
	if timeout <= 0 {
		return Credential{}, false
	}
	if ctx == nil {
		ctx = context.Background()
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		waiter, registered := m.registerWaiter(sessionID)
		if !registered {
			return Credential{}, false
		}
		if cred, ok := m.Credential(sessionID); ok {
			m.removeWaiter(sessionID, waiter)
			return cred, true
		}

		select {
		case <-waiter:
		case <-ctx.Done():
			m.removeWaiter(sessionID, waiter)
			return Credential{}, false
		case <-timer.C:
			m.removeWaiter(sessionID, waiter)
			return Credential{}, false
		}
	}
}

// Clear removes the session credential so the next tool call starts a new
// authorization.
func (m *Manager) Clear(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return
	}

	delete(m.sessions, sessionID)
	m.notifyLocked(sessionID)
}

// Close drops every pending authorization and credential, wakes every waiter
// and marks the manager as closed: no entry point accepts new state or
// reports a credential afterwards. It is idempotent.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return
	}
	m.closed = true
	m.pending = make(map[string]Pending)
	m.sessionPending = make(map[string]string)
	m.sessions = make(map[string]*sessionEntry)
	for sessionID, set := range m.waiters {
		for waiter := range set {
			close(waiter)
		}
		delete(m.waiters, sessionID)
	}
}

// pruneLocked removes expired pending transactions and session credentials.
// The caller must hold the lock.
func (m *Manager) pruneLocked(now time.Time) {
	for eid, pending := range m.pending {
		if !now.Before(pending.ExpiresAt) {
			delete(m.pending, eid)
			if m.sessionPending[pending.SessionID] == eid {
				delete(m.sessionPending, pending.SessionID)
			}
		}
	}
	for sessionID, entry := range m.sessions {
		if !now.Before(entry.credential.ExpiresAt) {
			delete(m.sessions, sessionID)
		}
	}
}

// evictPendingLocked drops the oldest pending authorization when the capacity
// is reached. The caller must hold the lock.
func (m *Manager) evictPendingLocked() {
	if len(m.pending) < m.maxPending {
		return
	}
	var oldestEID string
	var oldest Pending
	first := true
	for eid, pending := range m.pending {
		if first || pending.CreatedAt.Before(oldest.CreatedAt) {
			oldestEID = eid
			oldest = pending
			first = false
		}
	}
	if oldestEID == "" {
		return
	}
	delete(m.pending, oldestEID)
	if m.sessionPending[oldest.SessionID] == oldestEID {
		delete(m.sessionPending, oldest.SessionID)
	}
}

// evictSessionLocked drops the earliest bound session when the capacity is
// reached. The caller must hold the lock.
func (m *Manager) evictSessionLocked() {
	var oldestID string
	var oldest time.Time
	first := true
	for sessionID, entry := range m.sessions {
		if first || entry.credential.BoundAt.Before(oldest) {
			oldestID = sessionID
			oldest = entry.credential.BoundAt
			first = false
		}
	}
	if oldestID == "" {
		return
	}
	delete(m.sessions, oldestID)
	m.notifyLocked(oldestID)
}

// registerWaiter creates the wake-up channel of a waiting session. The
// boolean is false when the manager is closed, so the caller stops waiting
// instead of registering again.
func (m *Manager) registerWaiter(sessionID string) (chan struct{}, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return nil, false
	}

	set, ok := m.waiters[sessionID]
	if !ok {
		set = make(map[chan struct{}]struct{})
		m.waiters[sessionID] = set
	}
	waiter := make(chan struct{})
	set[waiter] = struct{}{}
	return waiter, true
}

// removeWaiter drops a wake-up channel that is no longer awaited.
func (m *Manager) removeWaiter(sessionID string, waiter chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()

	set, ok := m.waiters[sessionID]
	if !ok {
		return
	}
	delete(set, waiter)
	if len(set) == 0 {
		delete(m.waiters, sessionID)
	}
}

// notifyLocked wakes every waiter of the session. The caller must hold the
// lock.
func (m *Manager) notifyLocked(sessionID string) {
	set, ok := m.waiters[sessionID]
	if !ok {
		return
	}
	for waiter := range set {
		close(waiter)
	}
	delete(m.waiters, sessionID)
}

// newElicitationID returns a random one-time elicitation identifier.
func newElicitationID() (string, bool) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", false
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), true
}
