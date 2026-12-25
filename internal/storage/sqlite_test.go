package storage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := NewSQLite(":memory:", log)
	if err != nil {
		t.Fatalf("NewSQLite(:memory:) error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestNewSQLiteMigrationsIdempotent(t *testing.T) {
	store := newTestStore(t)

	if err := store.Ping(context.Background()); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	// Re-running migrate should be a no-op.
	if err := store.migrate(); err != nil {
		t.Fatalf("second migrate() error = %v", err)
	}

	var count int
	if err := store.DB().QueryRow(`SELECT COUNT(1) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("query schema_migrations error = %v", err)
	}
	if count != len(migrations) {
		t.Fatalf("expected %d migrations recorded, got %d", len(migrations), count)
	}
}

func TestPlayerCRUD(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.GetPlayer(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	player := &Player{
		UserID:      "user-123",
		Name:        "Alden",
		Class:       "warrior",
		Level:       1,
		Exp:         0,
		Gold:        50,
		HP:          120,
		MaxHP:       120,
		MP:          30,
		MaxMP:       30,
		ATK:         15,
		DEF:         10,
		CritRate:    0.05,
		Stamina:     100,
		MaxStamina:  100,
		DailyStreak: 1,
		LastDailyAt: &now,
	}

	if err := store.CreatePlayer(ctx, player); err != nil {
		t.Fatalf("CreatePlayer() error = %v", err)
	}

	got, err := store.GetPlayer(ctx, "user-123")
	if err != nil {
		t.Fatalf("GetPlayer() error = %v", err)
	}
	if got.Name != "Alden" || got.Class != "warrior" || got.Gold != 50 {
		t.Fatalf("unexpected player loaded: %+v", got)
	}
	if got.LastDailyAt == nil {
		t.Fatalf("expected LastDailyAt to be populated")
	}

	got.Level = 2
	got.Exp = 150
	got.Gold = 200
	if err := store.UpdatePlayer(ctx, got); err != nil {
		t.Fatalf("UpdatePlayer() error = %v", err)
	}

	updated, err := store.GetPlayer(ctx, "user-123")
	if err != nil {
		t.Fatalf("GetPlayer() after update error = %v", err)
	}
	if updated.Level != 2 || updated.Exp != 150 || updated.Gold != 200 {
		t.Fatalf("unexpected updated player: %+v", updated)
	}

	if err := store.DeletePlayer(ctx, "user-123"); err != nil {
		t.Fatalf("DeletePlayer() error = %v", err)
	}

	if _, err := store.GetPlayer(ctx, "user-123"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
