package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// PlayerAchievement represents a row in player_achievements.
type PlayerAchievement struct {
	UserID        string
	AchievementID string
	Progress      int
	Unlocked      bool
	UnlockedAt    *time.Time
}

// PlayerPet represents an owned companion pet in player_pets.
type PlayerPet struct {
	ID        int64
	UserID    string
	PetID     string
	Name      string
	Level     int
	Exp       int64
	Active    bool
	CreatedAt time.Time
}

// UpdateAchievementProgress increments or sets high-water progress and unlocks the achievement if target reached.
// Returns (newlyUnlocked, updatedRow, err).
func (s *Store) UpdateAchievementProgress(
	ctx context.Context,
	userID, achievementID string,
	value, target int,
	isHighWater bool,
) (bool, *PlayerAchievement, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var currentProg, unlockedInt int
	var unlockedAt sql.NullTime
	err = tx.QueryRowContext(
		ctx,
		`SELECT progress, unlocked, unlocked_at FROM player_achievements WHERE user_id = ? AND achievement_id = ?`,
		userID, achievementID,
	).Scan(&currentProg, &unlockedInt, &unlockedAt)

	if errors.Is(err, sql.ErrNoRows) {
		currentProg = 0
		unlockedInt = 0
	} else if err != nil {
		return false, nil, err
	}

	nextProg := currentProg
	if isHighWater {
		if value > nextProg {
			nextProg = value
		}
	} else {
		nextProg += value
	}

	newlyUnlocked := false
	nextUnlocked := unlockedInt
	var nextUnlockedAt any
	if unlockedAt.Valid {
		nextUnlockedAt = unlockedAt.Time
	}
	if nextUnlocked == 0 && nextProg >= target {
		nextUnlocked = 1
		newlyUnlocked = true
		nextUnlockedAt = time.Now().UTC()
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO player_achievements (user_id, achievement_id, progress, unlocked, unlocked_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, achievement_id) DO UPDATE SET
			progress = excluded.progress,
			unlocked = excluded.unlocked,
			unlocked_at = COALESCE(player_achievements.unlocked_at, excluded.unlocked_at)`,
		userID, achievementID, nextProg, nextUnlocked, nextUnlockedAt,
	); err != nil {
		return false, nil, err
	}

	if err := tx.Commit(); err != nil {
		return false, nil, err
	}

	pa := &PlayerAchievement{
		UserID:        userID,
		AchievementID: achievementID,
		Progress:      nextProg,
		Unlocked:      nextUnlocked != 0,
	}
	if t, ok := nextUnlockedAt.(time.Time); ok {
		pa.UnlockedAt = &t
	}
	return newlyUnlocked, pa, nil
}

// GetPlayerAchievements returns all tracked achievements for userID.
func (s *Store) GetPlayerAchievements(ctx context.Context, userID string) (map[string]PlayerAchievement, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT user_id, achievement_id, progress, unlocked, unlocked_at FROM player_achievements WHERE user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]PlayerAchievement)
	for rows.Next() {
		var pa PlayerAchievement
		var unlockedInt int
		var ua sql.NullTime
		if err := rows.Scan(&pa.UserID, &pa.AchievementID, &pa.Progress, &unlockedInt, &ua); err != nil {
			return nil, err
		}
		pa.Unlocked = unlockedInt != 0
		if ua.Valid {
			t := ua.Time
			pa.UnlockedAt = &t
		}
		out[pa.AchievementID] = pa
	}
	return out, rows.Err()
}

// BuyPetTx atomically deducts gold and inserts a new pet for userID (auto-equipping if none active).
func (s *Store) BuyPetTx(ctx context.Context, userID, petID, name string, cost int64) (*PlayerPet, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var gold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&gold); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	if gold < cost {
		return nil, gold, ErrInsufficientGold
	}

	var owned int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM player_pets WHERE user_id = ? AND pet_id = ?`, userID, petID).Scan(&owned); err != nil {
		return nil, 0, err
	}
	if owned > 0 {
		return nil, gold, errors.New("bạn đã sở hữu Pet này rồi")
	}

	var activeCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM player_pets WHERE user_id = ? AND active = 1`, userID).Scan(&activeCount); err != nil {
		return nil, 0, err
	}
	activeFlag := 0
	if activeCount == 0 {
		activeFlag = 1
	}

	newGold := gold - cost
	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, newGold, userID); err != nil {
		return nil, 0, err
	}
	if activeFlag == 1 {
		if _, err := tx.ExecContext(ctx, `UPDATE players SET active_pet_id = ? WHERE user_id = ?`, petID, userID); err != nil {
			return nil, 0, err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO player_pets (user_id, pet_id, name, level, exp, active) VALUES (?, ?, ?, 1, 0, ?)`, userID, petID, name, activeFlag)
	if err != nil {
		return nil, 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return &PlayerPet{ID: id, UserID: userID, PetID: petID, Name: name, Level: 1, Active: activeFlag == 1}, newGold, nil
}

// GetPlayerPets returns all pets owned by userID.
func (s *Store) GetPlayerPets(ctx context.Context, userID string) ([]PlayerPet, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, user_id, pet_id, name, level, exp, active, created_at FROM player_pets WHERE user_id = ? ORDER BY active DESC, id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PlayerPet
	for rows.Next() {
		var p PlayerPet
		var activeInt int
		if err := rows.Scan(&p.ID, &p.UserID, &p.PetID, &p.Name, &p.Level, &p.Exp, &activeInt, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.Active = activeInt != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetActivePet returns the player's currently equipped pet, or ErrNotFound.
func (s *Store) GetActivePet(ctx context.Context, userID string) (*PlayerPet, error) {
	var p PlayerPet
	var activeInt int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, pet_id, name, level, exp, active, created_at FROM player_pets WHERE user_id = ? AND active = 1 LIMIT 1`,
		userID,
	).Scan(&p.ID, &p.UserID, &p.PetID, &p.Name, &p.Level, &p.Exp, &activeInt, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Active = activeInt != 0
	return &p, nil
}

// EquipPet sets petID as the player's single active companion pet.
func (s *Store) EquipPet(ctx context.Context, userID, petID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM player_pets WHERE user_id = ? AND pet_id = ?`, userID, petID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `UPDATE player_pets SET active = 0 WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE player_pets SET active = 1 WHERE user_id = ? AND pet_id = ?`, userID, petID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET active_pet_id = ? WHERE user_id = ?`, petID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// AddActivePetExp adds EXP to the player's active pet and handles level ups up to maxLevel.
func (s *Store) AddActivePetExp(ctx context.Context, userID string, gained int64, maxLevel int, expForLevel func(int) int64) (int, error) {
	if gained <= 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var level int
	var exp int64
	err = tx.QueryRowContext(ctx, `SELECT id, level, exp FROM player_pets WHERE user_id = ? AND active = 1 LIMIT 1`, userID).Scan(&id, &level, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	exp += gained
	levelsGained := 0
	for level < maxLevel {
		need := expForLevel(level)
		if exp < need {
			break
		}
		exp -= need
		level++
		levelsGained++
	}
	if _, err := tx.ExecContext(ctx, `UPDATE player_pets SET level = ?, exp = ? WHERE id = ?`, level, exp, id); err != nil {
		return 0, fmt.Errorf("update pet exp: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return levelsGained, nil
}
