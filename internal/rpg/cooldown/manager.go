package cooldown

import (
	"context"
	"sync"
	"time"
)

type key struct {
	userID string
	action string
}

// Manager tracks per-user, per-action cooldowns in memory with thread-safe operations.
type Manager struct {
	mu      sync.Mutex
	entries map[key]time.Time
	now     func() time.Time
}

// NewManager creates a new in-memory cooldown manager.
func NewManager() *Manager {
	return &Manager{
		entries: make(map[key]time.Time),
		now:     time.Now,
	}
}

// TryAcquire atomically checks whether (userID, action) is off cooldown.
// If off cooldown, it sets the cooldown for duration and returns (0, true).
// If still on cooldown, it returns (remainingDuration, false).
func (m *Manager) TryAcquire(userID, action string, duration time.Duration) (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	k := key{userID: userID, action: action}
	if expiresAt, exists := m.entries[k]; exists {
		if remaining := expiresAt.Sub(now); remaining > 0 {
			return remaining, false
		}
	}

	if duration > 0 {
		m.entries[k] = now.Add(duration)
	} else {
		delete(m.entries, k)
	}
	return 0, true
}

// Remaining returns the remaining cooldown duration for (userID, action), or 0 if ready.
func (m *Manager) Remaining(userID, action string) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()

	k := key{userID: userID, action: action}
	expiresAt, exists := m.entries[k]
	if !exists {
		return 0
	}
	remaining := expiresAt.Sub(m.now())
	if remaining <= 0 {
		delete(m.entries, k)
		return 0
	}
	return remaining
}

// Set explicitly sets or overwrites the cooldown for (userID, action).
func (m *Manager) Set(userID, action string, duration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	k := key{userID: userID, action: action}
	if duration <= 0 {
		delete(m.entries, k)
		return
	}
	m.entries[k] = m.now().Add(duration)
}

// Reset clears any active cooldown for (userID, action).
func (m *Manager) Reset(userID, action string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.entries, key{userID: userID, action: action})
}

// Cleanup removes expired cooldown entries and returns the number of entries removed.
func (m *Manager) Cleanup() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	removed := 0
	for k, expiresAt := range m.entries {
		if !expiresAt.After(now) {
			delete(m.entries, k)
			removed++
		}
	}
	return removed
}

// StartCleanupLoop periodically prunes expired cooldowns until ctx is canceled.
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
