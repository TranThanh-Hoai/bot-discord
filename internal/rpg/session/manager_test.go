package session

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestSessionLifecycle(t *testing.T) {
	m := NewManager()
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return currentTime }

	s, err := m.Create("u1", "battle", 2*time.Minute, map[string]int{"hp": 100})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if s.ID == "" || s.UserID != "u1" || s.Kind != "battle" {
		t.Fatalf("unexpected session: %+v", s)
	}

	// Second active session for same user must fail.
	if _, err := m.Create("u1", "dungeon", 2*time.Minute, nil); !errors.Is(err, ErrUserHasActiveSession) {
		t.Fatalf("expected ErrUserHasActiveSession, got %v", err)
	}

	// Lookup by ID and by User.
	if _, ok := m.Get(s.ID); !ok {
		t.Fatalf("Get(%q) expected found", s.ID)
	}
	if _, ok := m.GetByUser("u1"); !ok {
		t.Fatalf("GetByUser(u1) expected found")
	}

	// Touch extends TTL.
	currentTime = currentTime.Add(90 * time.Second)
	if !m.Touch(s.ID, 2*time.Minute) {
		t.Fatalf("Touch() expected true")
	}
	currentTime = currentTime.Add(90 * time.Second)
	if _, ok := m.Get(s.ID); !ok {
		t.Fatalf("session should still be alive after Touch")
	}

	// End removes session and lets user start a new one.
	m.End(s.ID)
	if _, ok := m.Get(s.ID); ok {
		t.Fatalf("expected session to be gone after End")
	}
	if _, err := m.Create("u1", "battle", time.Minute, nil); err != nil {
		t.Fatalf("expected Create after End to succeed, got %v", err)
	}
}

func TestSessionExpiryAndCleanup(t *testing.T) {
	m := NewManager()
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return currentTime }

	s1, err := m.Create("u1", "battle", 30*time.Second, nil)
	if err != nil {
		t.Fatalf("Create u1 error = %v", err)
	}
	if _, err := m.Create("u2", "battle", 5*time.Minute, nil); err != nil {
		t.Fatalf("Create u2 error = %v", err)
	}

	currentTime = currentTime.Add(1 * time.Minute)
	if removed := m.Cleanup(); removed != 1 {
		t.Fatalf("Cleanup() removed %d, want 1", removed)
	}
	if _, ok := m.Get(s1.ID); ok {
		t.Fatalf("expected s1 to be expired")
	}
	if _, ok := m.GetByUser("u2"); !ok {
		t.Fatalf("expected u2 session to remain active")
	}
}

func TestSessionWithLockSerializesUpdates(t *testing.T) {
	m := NewManager()

	type battleState struct {
		turns int
	}
	s, err := m.Create("u1", "battle", 5*time.Minute, &battleState{})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.WithLock(s.ID, func(sess *Session) error {
				st := sess.Data.(*battleState)
				st.turns++
				return nil
			}); err != nil {
				t.Errorf("WithLock() error = %v", err)
			}
		}()
	}
	wg.Wait()

	if got := s.Data.(*battleState).turns; got != 50 {
		t.Fatalf("expected 50 serialized turns, got %d", got)
	}
}
