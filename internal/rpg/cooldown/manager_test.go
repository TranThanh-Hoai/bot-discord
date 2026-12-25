package cooldown

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCooldownLifecycle(t *testing.T) {
	m := NewManager()
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return currentTime }

	rem, ok := m.TryAcquire("u1", "hunt", 10*time.Second)
	if !ok || rem != 0 {
		t.Fatalf("first TryAcquire = (%v, %v), want (0, true)", rem, ok)
	}

	// Advance 4 seconds: should still have 6s left.
	currentTime = currentTime.Add(4 * time.Second)
	rem, ok = m.TryAcquire("u1", "hunt", 10*time.Second)
	if ok || rem != 6*time.Second {
		t.Fatalf("second TryAcquire = (%v, %v), want (6s, false)", rem, ok)
	}

	// Different action on same user is independent.
	if rem, ok = m.TryAcquire("u1", "daily", 24*time.Hour); !ok || rem != 0 {
		t.Fatalf("independent action TryAcquire = (%v, %v), want (0, true)", rem, ok)
	}

	// Advance past 10s: hunt should succeed again.
	currentTime = currentTime.Add(7 * time.Second)
	if got := m.Remaining("u1", "hunt"); got != 0 {
		t.Fatalf("expected 0 remaining after expiry, got %v", got)
	}
	if _, ok := m.TryAcquire("u1", "hunt", 10*time.Second); !ok {
		t.Fatalf("expected TryAcquire to succeed after expiry")
	}

	// Reset clears cooldown immediately.
	m.Reset("u1", "hunt")
	if got := m.Remaining("u1", "hunt"); got != 0 {
		t.Fatalf("expected 0 remaining after Reset, got %v", got)
	}
}

func TestCooldownCleanup(t *testing.T) {
	m := NewManager()
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return currentTime }

	m.Set("u1", "hunt", 5*time.Second)
	m.Set("u2", "hunt", 20*time.Second)

	currentTime = currentTime.Add(10 * time.Second)
	if removed := m.Cleanup(); removed != 1 {
		t.Fatalf("Cleanup() removed %d entries, want 1", removed)
	}
	if m.Remaining("u2", "hunt") != 10*time.Second {
		t.Fatalf("expected u2 to still have 10s remaining")
	}
}

func TestCooldownConcurrentAcquire(t *testing.T) {
	m := NewManager()

	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := m.TryAcquire("u1", "hunt", time.Minute); ok {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()

	if successes.Load() != 1 {
		t.Fatalf("expected exactly 1 concurrent acquire to succeed, got %d", successes.Load())
	}
}
