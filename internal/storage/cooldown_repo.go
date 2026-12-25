package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// TryAcquireCooldown atomically checks and sets a persistent cooldown in player_cooldowns.
// Returns (remaining, false, nil) if the cooldown is still active; otherwise (0, true, nil).
func (s *Store) TryAcquireCooldown(
	ctx context.Context,
	key, action string,
	duration time.Duration,
	now time.Time,
) (remaining time.Duration, acquired bool, err error) {
	if duration <= 0 {
		return 0, true, nil
	}
	nowUTC := now.UTC().Truncate(time.Second)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("begin cooldown tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var expiresAt time.Time
	err = tx.QueryRowContext(
		ctx,
		`SELECT expires_at FROM player_cooldowns WHERE user_id = ? AND action = ?`,
		key, action,
	).Scan(&expiresAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("query cooldown %q/%q: %w", key, action, err)
	}
	if err == nil && expiresAt.UTC().After(nowUTC) {
		return expiresAt.UTC().Sub(nowUTC), false, nil
	}

	nextExpiry := nowUTC.Add(duration)
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO player_cooldowns (user_id, action, expires_at)
		 VALUES (?, ?, ?)
		 ON CONFLICT(user_id, action) DO UPDATE SET expires_at = excluded.expires_at`,
		key, action, nextExpiry,
	); err != nil {
		return 0, false, fmt.Errorf("upsert cooldown %q/%q: %w", key, action, err)
	}

	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("commit cooldown tx: %w", err)
	}
	return 0, true, nil
}

// GetCooldownRemaining returns the remaining duration of a persistent cooldown (0 if none or expired).
func (s *Store) GetCooldownRemaining(ctx context.Context, key, action string, now time.Time) (time.Duration, error) {
	var expiresAt time.Time
	err := s.db.QueryRowContext(
		ctx,
		`SELECT expires_at FROM player_cooldowns WHERE user_id = ? AND action = ?`,
		key, action,
	).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get cooldown %q/%q: %w", key, action, err)
	}
	rem := expiresAt.UTC().Sub(now.UTC())
	if rem < 0 {
		return 0, nil
	}
	return rem, nil
}

// CleanupExpiredCooldowns deletes expired rows from player_cooldowns.
func (s *Store) CleanupExpiredCooldowns(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(
		ctx,
		`DELETE FROM player_cooldowns WHERE expires_at <= ?`,
		now.UTC().Truncate(time.Second),
	)
	if err != nil {
		return 0, fmt.Errorf("cleanup expired cooldowns: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
