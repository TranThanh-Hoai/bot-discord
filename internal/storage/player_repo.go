package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound is returned when a requested record does not exist in storage.
var ErrNotFound = errors.New("record not found")

// Player represents an RPG character owned by a Discord user.
type Player struct {
	UserID           string
	Name             string
	Class            string
	Level            int
	Exp              int64
	Gold             int64
	HP               int
	MaxHP            int
	MP               int
	MaxMP            int
	ATK              int
	DEF              int
	CritRate         float64
	Stamina          int
	MaxStamina       int
	StaminaUpdatedAt *time.Time
	DailyStreak      int
	LastDailyAt      *time.Time
	TowerFloor       int
	DuelWins         int
	DuelLosses       int
	Subclass         string
	ActiveTitle      string
	ActivePetID      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CreatePlayer inserts a new player record.
func (s *Store) CreatePlayer(ctx context.Context, p *Player) error {
	const query = `
INSERT INTO players (
	user_id, name, class, level, exp, gold,
	hp, max_hp, mp, max_mp, atk, def, crit_rate,
	stamina, max_stamina, stamina_updated_at, daily_streak, last_daily_at, tower_floor,
	duel_wins, duel_losses, subclass, active_title, active_pet_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	now := time.Now().UTC()
	if p.StaminaUpdatedAt == nil {
		p.StaminaUpdatedAt = &now
	}

	_, err := s.db.ExecContext(ctx, query,
		p.UserID, p.Name, p.Class, p.Level, p.Exp, p.Gold,
		p.HP, p.MaxHP, p.MP, p.MaxMP, p.ATK, p.DEF, p.CritRate,
		p.Stamina, p.MaxStamina, p.StaminaUpdatedAt, p.DailyStreak, p.LastDailyAt, p.TowerFloor,
		p.DuelWins, p.DuelLosses, p.Subclass, p.ActiveTitle, p.ActivePetID,
	)
	if err != nil {
		return fmt.Errorf("create player %q: %w", p.UserID, err)
	}
	return nil
}

// GetPlayer fetches a player by Discord UserID. Returns ErrNotFound if absent.
func (s *Store) GetPlayer(ctx context.Context, userID string) (*Player, error) {
	const query = `
SELECT
	user_id, name, class, level, exp, gold,
	hp, max_hp, mp, max_mp, atk, def, crit_rate,
	stamina, max_stamina, stamina_updated_at, daily_streak, last_daily_at, tower_floor,
	duel_wins, duel_losses, subclass, active_title, active_pet_id, created_at, updated_at
FROM players
WHERE user_id = ?`

	var p Player
	var lastDaily sql.NullTime
	var staminaUpdated sql.NullTime
	err := s.db.QueryRowContext(ctx, query, userID).Scan(
		&p.UserID, &p.Name, &p.Class, &p.Level, &p.Exp, &p.Gold,
		&p.HP, &p.MaxHP, &p.MP, &p.MaxMP, &p.ATK, &p.DEF, &p.CritRate,
		&p.Stamina, &p.MaxStamina, &staminaUpdated, &p.DailyStreak, &lastDaily, &p.TowerFloor,
		&p.DuelWins, &p.DuelLosses, &p.Subclass, &p.ActiveTitle, &p.ActivePetID, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get player %q: %w", userID, err)
	}
	if lastDaily.Valid {
		t := lastDaily.Time
		p.LastDailyAt = &t
	}
	if staminaUpdated.Valid {
		t := staminaUpdated.Time
		p.StaminaUpdatedAt = &t
	}
	return &p, nil
}

// UpdatePlayer persists changes to an existing player record.
func (s *Store) UpdatePlayer(ctx context.Context, p *Player) error {
	const query = `
UPDATE players SET
	name = ?, class = ?, level = ?, exp = ?, gold = ?,
	hp = ?, max_hp = ?, mp = ?, max_mp = ?, atk = ?, def = ?, crit_rate = ?,
	stamina = ?, max_stamina = ?, stamina_updated_at = ?, daily_streak = ?, last_daily_at = ?,
	tower_floor = ?, subclass = ?, active_title = ?, active_pet_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE user_id = ?`

	res, err := s.db.ExecContext(ctx, query,
		p.Name, p.Class, p.Level, p.Exp, p.Gold,
		p.HP, p.MaxHP, p.MP, p.MaxMP, p.ATK, p.DEF, p.CritRate,
		p.Stamina, p.MaxStamina, p.StaminaUpdatedAt, p.DailyStreak, p.LastDailyAt,
		p.TowerFloor, p.Subclass, p.ActiveTitle, p.ActivePetID, p.UserID,
	)
	if err != nil {
		return fmt.Errorf("update player %q: %w", p.UserID, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check rows affected for player %q: %w", p.UserID, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePlayer removes a player and cascades to inventory items.
func (s *Store) DeletePlayer(ctx context.Context, userID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM players WHERE user_id = ?`, userID)
	if err != nil {
		return fmt.Errorf("delete player %q: %w", userID, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check rows affected on delete %q: %w", userID, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
