package storage

import "fmt"

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_rpg_schema",
		sql: `
CREATE TABLE IF NOT EXISTS players (
	user_id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	class TEXT NOT NULL,
	level INTEGER NOT NULL DEFAULT 1,
	exp INTEGER NOT NULL DEFAULT 0,
	gold INTEGER NOT NULL DEFAULT 0,
	hp INTEGER NOT NULL,
	max_hp INTEGER NOT NULL,
	mp INTEGER NOT NULL DEFAULT 0,
	max_mp INTEGER NOT NULL DEFAULT 0,
	atk INTEGER NOT NULL,
	def INTEGER NOT NULL,
	crit_rate REAL NOT NULL DEFAULT 0.05,
	stamina INTEGER NOT NULL DEFAULT 100,
	max_stamina INTEGER NOT NULL DEFAULT 100,
	daily_streak INTEGER NOT NULL DEFAULT 0,
	last_daily_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS inventory_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL REFERENCES players(user_id) ON DELETE CASCADE,
	item_id TEXT NOT NULL,
	quantity INTEGER NOT NULL DEFAULT 1,
	equipped INTEGER NOT NULL DEFAULT 0,
	upgrade_level INTEGER NOT NULL DEFAULT 0,
	rarity TEXT NOT NULL DEFAULT 'common',
	metadata_json TEXT NOT NULL DEFAULT '{}',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_inventory_user_id ON inventory_items(user_id);
CREATE INDEX IF NOT EXISTS idx_inventory_user_item ON inventory_items(user_id, item_id);

CREATE TABLE IF NOT EXISTS player_cooldowns (
	user_id TEXT NOT NULL,
	action TEXT NOT NULL,
	expires_at DATETIME NOT NULL,
	PRIMARY KEY (user_id, action)
);
`,
	},
	{
		version: 2,
		name:    "rpg_phase3_progression",
		sql: `
ALTER TABLE players ADD COLUMN tower_floor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE players ADD COLUMN stamina_updated_at DATETIME;

UPDATE players SET stamina_updated_at = CURRENT_TIMESTAMP WHERE stamina_updated_at IS NULL;

CREATE TABLE IF NOT EXISTS player_quests (
	user_id TEXT NOT NULL REFERENCES players(user_id) ON DELETE CASCADE,
	quest_id TEXT NOT NULL,
	period TEXT NOT NULL,
	period_key TEXT NOT NULL,
	progress INTEGER NOT NULL DEFAULT 0,
	target INTEGER NOT NULL,
	claimed INTEGER NOT NULL DEFAULT 0,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (user_id, quest_id, period_key)
);

CREATE INDEX IF NOT EXISTS idx_player_quests_user_period ON player_quests(user_id, period_key);
`,
	},
	{
		version: 3,
		name:    "rpg_phase4_social",
		sql: `
ALTER TABLE players ADD COLUMN duel_wins INTEGER NOT NULL DEFAULT 0;
ALTER TABLE players ADD COLUMN duel_losses INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS guilds (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	leader_id TEXT NOT NULL REFERENCES players(user_id),
	description TEXT NOT NULL DEFAULT '',
	level INTEGER NOT NULL DEFAULT 1,
	exp INTEGER NOT NULL DEFAULT 0,
	fund INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS guild_members (
	guild_id INTEGER NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL UNIQUE REFERENCES players(user_id) ON DELETE CASCADE,
	role TEXT NOT NULL DEFAULT 'member',
	contributed INTEGER NOT NULL DEFAULT 0,
	joined_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (guild_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_guild_members_guild_id ON guild_members(guild_id);
`,
	},
	{
		version: 4,
		name:    "rpg_phase5_endgame",
		sql: `
ALTER TABLE players ADD COLUMN subclass TEXT NOT NULL DEFAULT '';
ALTER TABLE players ADD COLUMN active_title TEXT NOT NULL DEFAULT '';
ALTER TABLE players ADD COLUMN active_pet_id TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS market_listings (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	seller_id TEXT NOT NULL REFERENCES players(user_id) ON DELETE CASCADE,
	item_id TEXT NOT NULL,
	quantity INTEGER NOT NULL,
	upgrade_level INTEGER NOT NULL DEFAULT 0,
	rarity TEXT NOT NULL DEFAULT 'common',
	metadata_json TEXT NOT NULL DEFAULT '{}',
	price INTEGER NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',
	buyer_id TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	expires_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_market_status_created ON market_listings(status, created_at DESC);

CREATE TABLE IF NOT EXISTS player_achievements (
	user_id TEXT NOT NULL REFERENCES players(user_id) ON DELETE CASCADE,
	achievement_id TEXT NOT NULL,
	progress INTEGER NOT NULL DEFAULT 0,
	unlocked INTEGER NOT NULL DEFAULT 0,
	unlocked_at DATETIME,
	PRIMARY KEY (user_id, achievement_id)
);

CREATE TABLE IF NOT EXISTS player_pets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL REFERENCES players(user_id) ON DELETE CASCADE,
	pet_id TEXT NOT NULL,
	name TEXT NOT NULL,
	level INTEGER NOT NULL DEFAULT 1,
	exp INTEGER NOT NULL DEFAULT 0,
	active INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_player_pets_user ON player_pets(user_id);
`,
	},
}

func (s *Store) migrate() error {
	const createTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);`
	if _, err := s.db.Exec(createTableSQL); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	for _, m := range migrations {
		var exists int
		err := s.db.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if exists > 0 {
			continue
		}

		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}

		if _, err := tx.Exec(m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("execute migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d (%s): %w", m.version, m.name, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.version, m.name, err)
		}

		s.log.Info("applied sqlite migration", "version", m.version, "name", m.name)
	}

	return nil
}
