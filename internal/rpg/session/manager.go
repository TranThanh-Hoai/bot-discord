package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	// ErrUserHasActiveSession is returned when a user tries to start a second concurrent session.
	ErrUserHasActiveSession = errors.New("user already has an active RPG session")
	// ErrSessionNotFound is returned when a session does not exist or has expired.
	ErrSessionNotFound = errors.New("session not found or expired")
)

// Session represents an in-memory active gameplay state (e.g., battle, dungeon, onboarding).
type Session struct {
	ID        string
	UserID    string
	Kind      string
	Data      any
	CreatedAt time.Time
	ExpiresAt time.Time

	mu sync.Mutex
}

// Manager coordinates active RPG sessions in memory, guaranteeing at most one active session
// per user and providing per-session locking to prevent double-click race conditions.
type Manager struct {
	mu       sync.Mutex
	byID     map[string]*Session
	byUserID map[string]*Session
	now      func() time.Time
}

// NewManager creates a new in-memory session manager.
func NewManager() *Manager {
	return &Manager{
		byID:     make(map[string]*Session),
		byUserID: make(map[string]*Session),
		now:      time.Now,
	}
}

// Create starts a new active session for userID. If the user already has a non-expired session,
// ErrUserHasActiveSession is returned.
func (m *Manager) Create(userID, kind string, ttl time.Duration, data any) (*Session, error) {
	if userID == "" {
		return nil, errors.New("userID must not be empty")
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	if existing, ok := m.byUserID[userID]; ok {
		if existing.ExpiresAt.After(now) {
			return nil, ErrUserHasActiveSession
		}
		m.deleteLocked(existing)
	}

	id, err := generateID()
	if err != nil {
		return nil, fmt.Errorf("generate session id: %w", err)
	}

	s := &Session{
		ID:        id,
		UserID:    userID,
		Kind:      kind,
		Data:      data,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}
	m.byID[s.ID] = s
	m.byUserID[s.UserID] = s
	return s, nil
}

// Get returns a non-expired session by ID.
func (m *Manager) Get(sessionID string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.byID[sessionID]
	if !ok {
		return nil, false
	}
	if !s.ExpiresAt.After(m.now()) {
		m.deleteLocked(s)
		return nil, false
	}
	return s, true
}

// GetByUser returns the active non-expired session for userID, if any.
func (m *Manager) GetByUser(userID string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.byUserID[userID]
	if !ok {
		return nil, false
	}
	if !s.ExpiresAt.After(m.now()) {
		m.deleteLocked(s)
		return nil, false
	}
	return s, true
}

// Touch extends a session's expiry by ttl from now. Returns false if the session is missing or expired.
func (m *Manager) Touch(sessionID string, ttl time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.byID[sessionID]
	if !ok {
		return false
	}
	now := m.now()
	if !s.ExpiresAt.After(now) {
		m.deleteLocked(s)
		return false
	}
	s.ExpiresAt = now.Add(ttl)
	return true
}

// WithLock locks a specific session and invokes fn so turn actions on the same session execute serially.
// Returns ErrSessionNotFound if the session does not exist or has expired.
func (m *Manager) WithLock(sessionID string, fn func(s *Session) error) error {
	s, ok := m.Get(sessionID)
	if !ok {
		return ErrSessionNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-check that the session is still registered and not expired after acquiring the lock.
	if _, stillActive := m.Get(sessionID); !stillActive {
		return ErrSessionNotFound
	}

	return fn(s)
}

// End removes a session by ID.
func (m *Manager) End(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.byID[sessionID]; ok {
		m.deleteLocked(s)
	}
}

// EndByUser removes the active session for userID, if any.
func (m *Manager) EndByUser(userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.byUserID[userID]; ok {
		m.deleteLocked(s)
	}
}

// Cleanup prunes all expired sessions and returns the count removed.
func (m *Manager) Cleanup() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	removed := 0
	for _, s := range m.byID {
		if !s.ExpiresAt.After(now) {
			m.deleteLocked(s)
			removed++
		}
	}
	return removed
}

// StartCleanupLoop periodically prunes expired sessions until ctx is canceled.
func (m *Manager) StartCleanupLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.Cleanup()
			}
		}
	}()
}

func (m *Manager) deleteLocked(s *Session) {
	delete(m.byID, s.ID)
	if cur, ok := m.byUserID[s.UserID]; ok && cur.ID == s.ID {
		delete(m.byUserID, s.UserID)
	}
}

func generateID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
