package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrAlreadyInGuild is returned when a user already belongs to a guild.
	ErrAlreadyInGuild = errors.New("player is already in a guild")
	// ErrGuildNameTaken is returned when creating a guild with a duplicate name.
	ErrGuildNameTaken = errors.New("guild name is already taken")
	// ErrNotInGuild is returned when a player is not a member of any guild.
	ErrNotInGuild = errors.New("player is not in a guild")
	// ErrGuildLeaderLeave is returned when the leader tries to leave a guild that still has other members.
	ErrGuildLeaderLeave = errors.New("leader must be last member to disband guild")
	// ErrNotGuildLeader is returned when a non-leader attempts a leader-only guild action.
	ErrNotGuildLeader = errors.New("only guild leader can perform this action")
	// ErrCannotKickLeader is returned when attempting to kick the guild leader.
	ErrCannotKickLeader = errors.New("cannot kick the guild leader")
	// ErrGuildMaxLevel is returned when trying to spend guild fund to upgrade a max-level guild.
	ErrGuildMaxLevel = errors.New("guild is already at maximum level")
	// ErrInvalidTrade is returned when a trade violates ownership, gold, or equipment constraints.
	ErrInvalidTrade = errors.New("trade validation failed")
)

// Guild represents a player guild persisted in SQLite.
type Guild struct {
	ID          int64
	Name        string
	LeaderID    string
	Description string
	Level       int
	Exp         int64
	Fund        int64
	MemberCount int
	CreatedAt   time.Time
}

// GuildMember represents a member belonging to a guild.
type GuildMember struct {
	GuildID     int64
	UserID      string
	PlayerName  string
	PlayerLevel int
	Role        string
	Contributed int64
	JoinedAt    time.Time
}

// RecordDuelResult updates PvP win/loss counts and grants gold to the winner atomically.
func (s *Store) RecordDuelResult(ctx context.Context, winnerID, loserID string, goldReward int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin duel result tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE players SET duel_wins = duel_wins + 1, gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, goldReward, winnerID); err != nil {
		return fmt.Errorf("update duel winner: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET duel_losses = duel_losses + 1, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, loserID); err != nil {
		return fmt.Errorf("update duel loser: %w", err)
	}
	return tx.Commit()
}

// ExecuteTradeTx atomically swaps gold and unequipped inventory item IDs between userA and userB.
func (s *Store) ExecuteTradeTx(
	ctx context.Context,
	userA, userB string,
	goldA, goldB int64,
	itemIDsA, itemIDsB []int64,
) error {
	if userA == userB {
		return ErrInvalidTrade
	}
	if goldA < 0 || goldB < 0 {
		return ErrInvalidTrade
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin trade tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Validate gold balances
	var balA, balB int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userA).Scan(&balA); err != nil {
		return fmt.Errorf("query gold A: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userB).Scan(&balB); err != nil {
		return fmt.Errorf("query gold B: %w", err)
	}
	if balA < goldA || balB < goldB {
		return fmt.Errorf("%w: insufficient gold", ErrInvalidTrade)
	}

	// Validate & transfer items A -> B
	if err := s.transferTradeItemsTx(ctx, tx, userA, userB, itemIDsA); err != nil {
		return err
	}
	// Validate & transfer items B -> A
	if err := s.transferTradeItemsTx(ctx, tx, userB, userA, itemIDsB); err != nil {
		return err
	}

	// Update gold balances
	if goldA != goldB {
		netA := goldB - goldA
		netB := goldA - goldB
		if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, netA, userA); err != nil {
			return fmt.Errorf("update gold A: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, netB, userB); err != nil {
			return fmt.Errorf("update gold B: %w", err)
		}
	}

	return tx.Commit()
}

func (s *Store) transferTradeItemsTx(ctx context.Context, tx *sql.Tx, fromUser, toUser string, invIDs []int64) error {
	seen := make(map[int64]bool, len(invIDs))
	for _, id := range invIDs {
		if seen[id] {
			continue
		}
		seen[id] = true

		var owner, itemID, metaJSON string
		var equipped, qty, upgradeLevel int
		err := tx.QueryRowContext(
			ctx,
			`SELECT user_id, item_id, quantity, equipped, upgrade_level, metadata_json FROM inventory_items WHERE id = ?`,
			id,
		).Scan(&owner, &itemID, &qty, &equipped, &upgradeLevel, &metaJSON)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: item #%d missing", ErrInvalidTrade, id)
		}
		if err != nil {
			return fmt.Errorf("query trade item #%d: %w", id, err)
		}
		if owner != fromUser {
			return fmt.Errorf("%w: item #%d not owned by sender", ErrInvalidTrade, id)
		}
		if equipped != 0 {
			return fmt.Errorf("%w: item #%d is currently equipped", ErrInvalidTrade, id)
		}
		if metaJSON == "" {
			metaJSON = "{}"
		}

		// Merge cleanly into recipient's existing unequipped stack when item is stackable and unmodified.
		if s.isStackable != nil && s.isStackable(itemID) && upgradeLevel == 0 && metaJSON == "{}" {
			var existingID int64
			mergeErr := tx.QueryRowContext(
				ctx,
				`SELECT id FROM inventory_items
				 WHERE user_id = ? AND item_id = ? AND equipped = 0 AND upgrade_level = 0 AND metadata_json = '{}'
				 ORDER BY id ASC LIMIT 1`,
				toUser, itemID,
			).Scan(&existingID)
			if mergeErr == nil {
				if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET quantity = quantity + ? WHERE id = ?`, qty, existingID); err != nil {
					return fmt.Errorf("merge trade item #%d: %w", id, err)
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ?`, id); err != nil {
					return fmt.Errorf("delete merged trade item #%d: %w", id, err)
				}
				continue
			}
			if !errors.Is(mergeErr, sql.ErrNoRows) {
				return fmt.Errorf("lookup recipient stack for trade item #%d: %w", id, mergeErr)
			}
		}

		if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET user_id = ? WHERE id = ?`, toUser, id); err != nil {
			return fmt.Errorf("transfer item #%d: %w", id, err)
		}
	}
	return nil
}

// ListAllPlayers returns all players for leaderboard sorting.
func (s *Store) ListAllPlayers(ctx context.Context, limit int) ([]Player, error) {
	query := `
SELECT
	user_id, name, class, level, exp, gold,
	hp, max_hp, mp, max_mp, atk, def, crit_rate,
	stamina, max_stamina, stamina_updated_at, daily_streak, last_daily_at, tower_floor,
	duel_wins, duel_losses, subclass, active_title, active_pet_id, created_at, updated_at
FROM players`
	var args []any
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list players: %w", err)
	}
	defer rows.Close()

	var out []Player
	for rows.Next() {
		var p Player
		var lastDaily, staminaUpdated sql.NullTime
		if err := rows.Scan(
			&p.UserID, &p.Name, &p.Class, &p.Level, &p.Exp, &p.Gold,
			&p.HP, &p.MaxHP, &p.MP, &p.MaxMP, &p.ATK, &p.DEF, &p.CritRate,
			&p.Stamina, &p.MaxStamina, &staminaUpdated, &p.DailyStreak, &lastDaily, &p.TowerFloor,
			&p.DuelWins, &p.DuelLosses, &p.Subclass, &p.ActiveTitle, &p.ActivePetID, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan player row: %w", err)
		}
		if lastDaily.Valid {
			t := lastDaily.Time
			p.LastDailyAt = &t
		}
		if staminaUpdated.Valid {
			t := staminaUpdated.Time
			p.StaminaUpdatedAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateGuild creates a new guild and assigns leaderID as its leader.
func (s *Store) CreateGuild(ctx context.Context, leaderID, name, description string, createCost int64) (*Guild, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return nil, errors.New("guild name must not be empty")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create guild tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existing int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM guild_members WHERE user_id = ?`, leaderID).Scan(&existing); err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, ErrAlreadyInGuild
	}

	var gold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, leaderID).Scan(&gold); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if gold < createCost {
		return nil, ErrInsufficientGold
	}

	res, err := tx.ExecContext(ctx, `INSERT INTO guilds (name, leader_id, description, level, exp, fund) VALUES (?, ?, ?, 1, 0, 0)`, name, leaderID, description)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrGuildNameTaken
		}
		return nil, fmt.Errorf("insert guild: %w", err)
	}
	gid, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO guild_members (guild_id, user_id, role, contributed) VALUES (?, ?, 'leader', 0)`, gid, leaderID); err != nil {
		return nil, fmt.Errorf("insert guild leader: %w", err)
	}
	if createCost > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold - ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, createCost, leaderID); err != nil {
			return nil, fmt.Errorf("deduct guild create cost: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetGuildByID(ctx, gid)
}

// GetGuildByID returns guild info including member count.
func (s *Store) GetGuildByID(ctx context.Context, guildID int64) (*Guild, error) {
	const q = `
SELECT g.id, g.name, g.leader_id, g.description, g.level, g.exp, g.fund,
	(SELECT COUNT(1) FROM guild_members gm WHERE gm.guild_id = g.id),
	g.created_at
FROM guilds g WHERE g.id = ?`
	var g Guild
	err := s.db.QueryRowContext(ctx, q, guildID).Scan(&g.ID, &g.Name, &g.LeaderID, &g.Description, &g.Level, &g.Exp, &g.Fund, &g.MemberCount, &g.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// GetGuildByName fetches a guild case-insensitively by name.
func (s *Store) GetGuildByName(ctx context.Context, name string) (*Guild, error) {
	const q = `SELECT id FROM guilds WHERE LOWER(name) = LOWER(?)`
	var id int64
	if err := s.db.QueryRowContext(ctx, q, strings.TrimSpace(name)).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s.GetGuildByID(ctx, id)
}

// GetPlayerGuild returns the guild a player currently belongs to, or ErrNotInGuild.
func (s *Store) GetPlayerGuild(ctx context.Context, userID string) (*Guild, error) {
	var gid int64
	err := s.db.QueryRowContext(ctx, `SELECT guild_id FROM guild_members WHERE user_id = ?`, userID).Scan(&gid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotInGuild
	}
	if err != nil {
		return nil, err
	}
	return s.GetGuildByID(ctx, gid)
}

// ListGuilds returns top guilds ordered by level and fund.
func (s *Store) ListGuilds(ctx context.Context, limit int) ([]Guild, error) {
	if limit <= 0 {
		limit = 10
	}
	const q = `
SELECT g.id, g.name, g.leader_id, g.description, g.level, g.exp, g.fund,
	(SELECT COUNT(1) FROM guild_members gm WHERE gm.guild_id = g.id),
	g.created_at
FROM guilds g
ORDER BY g.level DESC, g.fund DESC, g.id ASC
LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Guild
	for rows.Next() {
		var g Guild
		if err := rows.Scan(&g.ID, &g.Name, &g.LeaderID, &g.Description, &g.Level, &g.Exp, &g.Fund, &g.MemberCount, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// JoinGuild adds userID to guildID.
func (s *Store) JoinGuild(ctx context.Context, userID string, guildID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var existing int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM guild_members WHERE user_id = ?`, userID).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return ErrAlreadyInGuild
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO guild_members (guild_id, user_id, role, contributed) VALUES (?, ?, 'member', 0)`, guildID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// LeaveGuild removes userID from their guild; if the last member (leader) leaves, the guild is deleted.
func (s *Store) LeaveGuild(ctx context.Context, userID string) (disbanded bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var gid int64
	var role string
	err = tx.QueryRowContext(ctx, `SELECT guild_id, role FROM guild_members WHERE user_id = ?`, userID).Scan(&gid, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotInGuild
	}
	if err != nil {
		return false, err
	}

	var memberCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM guild_members WHERE guild_id = ?`, gid).Scan(&memberCount); err != nil {
		return false, err
	}

	if role == "leader" && memberCount > 1 {
		return false, ErrGuildLeaderLeave
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM guild_members WHERE user_id = ?`, userID); err != nil {
		return false, err
	}
	if memberCount <= 1 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM guilds WHERE id = ?`, gid); err != nil {
			return false, err
		}
		disbanded = true
	}
	return disbanded, tx.Commit()
}

// GetGuildMembers lists members of a guild joined with player names/levels.
func (s *Store) GetGuildMembers(ctx context.Context, guildID int64) ([]GuildMember, error) {
	const q = `
SELECT gm.guild_id, gm.user_id, p.name, p.level, gm.role, gm.contributed, gm.joined_at
FROM guild_members gm
JOIN players p ON p.user_id = gm.user_id
WHERE gm.guild_id = ?
ORDER BY CASE WHEN gm.role = 'leader' THEN 0 ELSE 1 END, gm.contributed DESC, gm.joined_at ASC`
	rows, err := s.db.QueryContext(ctx, q, guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GuildMember
	for rows.Next() {
		var m GuildMember
		if err := rows.Scan(&m.GuildID, &m.UserID, &m.PlayerName, &m.PlayerLevel, &m.Role, &m.Contributed, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DonateGuildFund transfers gold from userID into their guild fund, grants guild EXP, and levels up if eligible.
func (s *Store) DonateGuildFund(ctx context.Context, userID string, amount int64) (*Guild, int, error) {
	if amount <= 0 {
		return nil, 0, errors.New("donation amount must be positive")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var gid int64
	if err := tx.QueryRowContext(ctx, `SELECT guild_id FROM guild_members WHERE user_id = ?`, userID).Scan(&gid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, ErrNotInGuild
		}
		return nil, 0, err
	}

	var gold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&gold); err != nil {
		return nil, 0, err
	}
	if gold < amount {
		return nil, 0, ErrInsufficientGold
	}

	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold - ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, amount, userID); err != nil {
		return nil, 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guild_members SET contributed = contributed + ? WHERE guild_id = ? AND user_id = ?`, amount, gid, userID); err != nil {
		return nil, 0, err
	}

	var level int
	var exp int64
	if err := tx.QueryRowContext(ctx, `SELECT level, exp FROM guilds WHERE id = ?`, gid).Scan(&level, &exp); err != nil {
		return nil, 0, err
	}
	levelsGained := 0
	if level >= 10 {
		exp = 0
	} else {
		exp += amount / 5
		for {
			needed := int64(level * 200)
			if exp < needed || level >= 10 {
				if level >= 10 {
					exp = 0
				}
				break
			}
			exp -= needed
			level++
			levelsGained++
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guilds SET fund = fund + ?, level = ?, exp = ? WHERE id = ?`, amount, level, exp, gid); err != nil {
		return nil, 0, err
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	g, err := s.GetGuildByID(ctx, gid)
	return g, levelsGained, err
}

// AddGuildExp awards guild EXP (e.g., from guild raid) and handles level ups.
func (s *Store) AddGuildExp(ctx context.Context, guildID int64, gainedExp int64, bonusFund int64) (*Guild, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var level int
	var exp int64
	if err := tx.QueryRowContext(ctx, `SELECT level, exp FROM guilds WHERE id = ?`, guildID).Scan(&level, &exp); err != nil {
		return nil, 0, err
	}
	levelsGained := 0
	if level >= 10 {
		exp = 0
	} else {
		exp += gainedExp
		for {
			needed := int64(level * 200)
			if exp < needed || level >= 10 {
				if level >= 10 {
					exp = 0
				}
				break
			}
			exp -= needed
			level++
			levelsGained++
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guilds SET level = ?, exp = ?, fund = fund + ? WHERE id = ?`, level, exp, bonusFund, guildID); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	g, err := s.GetGuildByID(ctx, guildID)
	return g, levelsGained, err
}

// KickGuildMember removes targetID from the leader's guild.
func (s *Store) KickGuildMember(ctx context.Context, leaderID, targetID string) error {
	if leaderID == targetID {
		return ErrCannotKickLeader
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var leaderGID int64
	var leaderRole string
	err = tx.QueryRowContext(ctx, `SELECT guild_id, role FROM guild_members WHERE user_id = ?`, leaderID).Scan(&leaderGID, &leaderRole)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotInGuild
	}
	if err != nil {
		return err
	}
	if leaderRole != "leader" {
		return ErrNotGuildLeader
	}

	var targetGID int64
	var targetRole string
	err = tx.QueryRowContext(ctx, `SELECT guild_id, role FROM guild_members WHERE user_id = ?`, targetID).Scan(&targetGID, &targetRole)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotInGuild
	}
	if err != nil {
		return err
	}
	if targetGID != leaderGID {
		return ErrNotInGuild
	}
	if targetRole == "leader" {
		return ErrCannotKickLeader
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM guild_members WHERE guild_id = ? AND user_id = ?`, leaderGID, targetID); err != nil {
		return err
	}
	return tx.Commit()
}

// TransferGuildLeader transfers guild leadership from leaderID to newLeaderID within the same guild.
func (s *Store) TransferGuildLeader(ctx context.Context, leaderID, newLeaderID string) error {
	if leaderID == newLeaderID {
		return errors.New("cannot transfer leadership to yourself")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var leaderGID int64
	var leaderRole string
	err = tx.QueryRowContext(ctx, `SELECT guild_id, role FROM guild_members WHERE user_id = ?`, leaderID).Scan(&leaderGID, &leaderRole)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotInGuild
	}
	if err != nil {
		return err
	}
	if leaderRole != "leader" {
		return ErrNotGuildLeader
	}

	var targetGID int64
	err = tx.QueryRowContext(ctx, `SELECT guild_id FROM guild_members WHERE user_id = ?`, newLeaderID).Scan(&targetGID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotInGuild
	}
	if err != nil {
		return err
	}
	if targetGID != leaderGID {
		return ErrNotInGuild
	}

	if _, err := tx.ExecContext(ctx, `UPDATE guild_members SET role = 'member' WHERE guild_id = ? AND user_id = ?`, leaderGID, leaderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guild_members SET role = 'leader' WHERE guild_id = ? AND user_id = ?`, leaderGID, newLeaderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guilds SET leader_id = ? WHERE id = ?`, newLeaderID, leaderGID); err != nil {
		return err
	}
	return tx.Commit()
}

// SpendGuildFund spends gold from the leader's guild fund to grant guild EXP and level up if eligible.
func (s *Store) SpendGuildFund(ctx context.Context, leaderID string, amount int64, gainedExp int64) (*Guild, int, error) {
	if amount <= 0 {
		return nil, 0, errors.New("amount must be positive")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var gid int64
	var role string
	err = tx.QueryRowContext(ctx, `SELECT guild_id, role FROM guild_members WHERE user_id = ?`, leaderID).Scan(&gid, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrNotInGuild
	}
	if err != nil {
		return nil, 0, err
	}
	if role != "leader" {
		return nil, 0, ErrNotGuildLeader
	}

	var fund int64
	var level int
	var exp int64
	if err := tx.QueryRowContext(ctx, `SELECT fund, level, exp FROM guilds WHERE id = ?`, gid).Scan(&fund, &level, &exp); err != nil {
		return nil, 0, err
	}
	if level >= 10 {
		return nil, 0, ErrGuildMaxLevel
	}
	if fund < amount {
		return nil, 0, ErrInsufficientGold
	}

	exp += gainedExp
	levelsGained := 0
	for {
		needed := int64(level * 200)
		if exp < needed || level >= 10 {
			if level >= 10 {
				exp = 0
			}
			break
		}
		exp -= needed
		level++
		levelsGained++
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guilds SET fund = fund - ?, level = ?, exp = ? WHERE id = ?`, amount, level, exp, gid); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	g, err := s.GetGuildByID(ctx, gid)
	return g, levelsGained, err
}
