package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrQuestAlreadyClaimed is returned when trying to claim a quest reward twice.
	ErrQuestAlreadyClaimed = errors.New("quest already claimed")
	// ErrQuestNotCompleted is returned when trying to claim an incomplete quest.
	ErrQuestNotCompleted = errors.New("quest not completed")
)

// PlayerQuest represents a persisted progress record for a daily or weekly quest.
type PlayerQuest struct {
	UserID    string
	QuestID   string
	Period    string
	PeriodKey string
	Progress  int
	Target    int
	Claimed   bool
	UpdatedAt time.Time
}

// GetPlayerQuests returns all quest progress records for userID within the given period keys.
func (s *Store) GetPlayerQuests(ctx context.Context, userID string, periodKeys ...string) (map[string]PlayerQuest, error) {
	out := make(map[string]PlayerQuest)
	if len(periodKeys) == 0 {
		return out, nil
	}

	query := `SELECT user_id, quest_id, period, period_key, progress, target, claimed, updated_at FROM player_quests WHERE user_id = ? AND period_key IN (`
	args := make([]any, 0, len(periodKeys)+1)
	args = append(args, userID)
	for i, pk := range periodKeys {
		if i > 0 {
			query += ","
		}
		query += "?"
		args = append(args, pk)
	}
	query += ")"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get player quests for %q: %w", userID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var q PlayerQuest
		var claimedInt int
		if err := rows.Scan(&q.UserID, &q.QuestID, &q.Period, &q.PeriodKey, &q.Progress, &q.Target, &claimedInt, &q.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan player quest: %w", err)
		}
		q.Claimed = claimedInt != 0
		out[q.QuestID] = q
	}
	return out, rows.Err()
}

// IncrementQuestProgress adds delta to a player's quest progress (clamped to target).
func (s *Store) IncrementQuestProgress(
	ctx context.Context,
	userID, questID, period, periodKey string,
	target, delta int,
) error {
	if delta <= 0 || target <= 0 {
		return nil
	}

	const query = `
INSERT INTO player_quests (user_id, quest_id, period, period_key, progress, target, claimed, updated_at)
VALUES (?, ?, ?, ?, MIN(?, ?), ?, 0, CURRENT_TIMESTAMP)
ON CONFLICT(user_id, quest_id, period_key) DO UPDATE SET
	progress = MIN(target, progress + ?),
	updated_at = CURRENT_TIMESTAMP`

	if _, err := s.db.ExecContext(ctx, query, userID, questID, period, periodKey, delta, target, target, delta); err != nil {
		return fmt.Errorf("increment quest %q for %q: %w", questID, userID, err)
	}
	return nil
}

// ClaimQuestReward marks a completed quest as claimed and grants gold atomically.
func (s *Store) ClaimQuestReward(
	ctx context.Context,
	userID, questID, periodKey string,
	goldReward int64,
	itemID string,
	itemQty int,
	itemStackable bool,
	itemRarity string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin claim quest tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var progress, target, claimed int
	err = tx.QueryRowContext(
		ctx,
		`SELECT progress, target, claimed FROM player_quests WHERE user_id = ? AND quest_id = ? AND period_key = ?`,
		userID, questID, periodKey,
	).Scan(&progress, &target, &claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrQuestNotCompleted
	}
	if err != nil {
		return fmt.Errorf("query quest for claim: %w", err)
	}
	if claimed != 0 {
		return ErrQuestAlreadyClaimed
	}
	if progress < target {
		return ErrQuestNotCompleted
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE player_quests SET claimed = 1, updated_at = CURRENT_TIMESTAMP WHERE user_id = ? AND quest_id = ? AND period_key = ?`,
		userID, questID, periodKey,
	); err != nil {
		return fmt.Errorf("mark quest claimed: %w", err)
	}

	if goldReward > 0 {
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE players SET gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`,
			goldReward, userID,
		); err != nil {
			return fmt.Errorf("grant quest gold: %w", err)
		}
	}

	if itemID != "" && itemQty > 0 {
		if _, err := addItemTx(ctx, tx, userID, itemID, itemQty, itemStackable, itemRarity, "{}"); err != nil {
			return fmt.Errorf("grant quest item: %w", err)
		}
	}

	return tx.Commit()
}
