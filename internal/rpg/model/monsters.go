package model

// LootDrop describes a potential item drop from defeating a monster.
type LootDrop struct {
	ItemID string
	Chance float64
	MinQty int
	MaxQty int
}

// MonsterDef defines a monster encounter template.
type MonsterDef struct {
	ID         string
	Name       string
	Emoji      string
	Zone       string
	MinLevel   int
	MaxLevel   int
	BaseLevel  int
	HP         int
	ATK        int
	DEF        int
	CritRate   float64
	DamageType DamageType
	ExpReward  int64
	GoldMin    int64
	GoldMax    int64
	Drops      []LootDrop
}

var monsterOrder = []string{
	"green_slime",
	"wild_wolf",
	"goblin_thief",
	"vampire_bat",
	"skeleton_warrior",
	"giant_spider",
	"orc_berserker",
	"dark_mage",
	"phantom_knight",
	"flame_wyrmling",
	"ancient_golem",
}

var monsters = map[string]MonsterDef{
	// Khu Rừng Khởi Đầu (Lv 1-3)
	"green_slime": {
		ID:         "green_slime",
		Name:       "Slime Xanh",
		Emoji:      "🟢",
		Zone:       "Khu Rừng Khởi Đầu",
		MinLevel:   1,
		MaxLevel:   3,
		BaseLevel:  1,
		HP:         55,
		ATK:        10,
		DEF:        3,
		CritRate:   0.04,
		DamageType: DamagePhysical,
		ExpReward:  35,
		GoldMin:    12,
		GoldMax:    22,
		Drops: []LootDrop{
			{ItemID: "hp_potion_small", Chance: 0.30, MinQty: 1, MaxQty: 1},
		},
	},
	"wild_wolf": {
		ID:         "wild_wolf",
		Name:       "Sói Hoang",
		Emoji:      "🐺",
		Zone:       "Khu Rừng Khởi Đầu",
		MinLevel:   1,
		MaxLevel:   4,
		BaseLevel:  2,
		HP:         75,
		ATK:        14,
		DEF:        4,
		CritRate:   0.08,
		DamageType: DamagePhysical,
		ExpReward:  50,
		GoldMin:    18,
		GoldMax:    32,
		Drops: []LootDrop{
			{ItemID: "hp_potion_small", Chance: 0.25, MinQty: 1, MaxQty: 1},
			{ItemID: "cloth_tunic", Chance: 0.08, MinQty: 1, MaxQty: 1},
		},
	},
	"goblin_thief": {
		ID:         "goblin_thief",
		Name:       "Goblin Trộm Vặt",
		Emoji:      "👺",
		Zone:       "Khu Rừng Khởi Đầu",
		MinLevel:   2,
		MaxLevel:   4,
		BaseLevel:  2,
		HP:         80,
		ATK:        15,
		DEF:        5,
		CritRate:   0.10,
		DamageType: DamagePhysical,
		ExpReward:  58,
		GoldMin:    26,
		GoldMax:    44,
		Drops: []LootDrop{
			{ItemID: "wooden_sword", Chance: 0.10, MinQty: 1, MaxQty: 1},
			{ItemID: "mp_potion_small", Chance: 0.25, MinQty: 1, MaxQty: 1},
		},
	},

	// Hang Động Bóng Tối (Lv 3-6)
	"vampire_bat": {
		ID:         "vampire_bat",
		Name:       "Dơi Hút Máu",
		Emoji:      "🦇",
		Zone:       "Hang Động Bóng Tối",
		MinLevel:   3,
		MaxLevel:   6,
		BaseLevel:  4,
		HP:         115,
		ATK:        21,
		DEF:        7,
		CritRate:   0.12,
		DamageType: DamagePhysical,
		ExpReward:  95,
		GoldMin:    38,
		GoldMax:    62,
		Drops: []LootDrop{
			{ItemID: "hp_potion_medium", Chance: 0.20, MinQty: 1, MaxQty: 1},
			{ItemID: "lucky_charm", Chance: 0.06, MinQty: 1, MaxQty: 1},
		},
	},
	"skeleton_warrior": {
		ID:         "skeleton_warrior",
		Name:       "Bộ Xương Chiến Binh",
		Emoji:      "💀",
		Zone:       "Hang Động Bóng Tối",
		MinLevel:   3,
		MaxLevel:   7,
		BaseLevel:  4,
		HP:         135,
		ATK:        23,
		DEF:        10,
		CritRate:   0.08,
		DamageType: DamagePhysical,
		ExpReward:  110,
		GoldMin:    45,
		GoldMax:    75,
		Drops: []LootDrop{
			{ItemID: "iron_blade", Chance: 0.06, MinQty: 1, MaxQty: 1},
			{ItemID: "leather_armor", Chance: 0.07, MinQty: 1, MaxQty: 1},
		},
	},
	"giant_spider": {
		ID:         "giant_spider",
		Name:       "Nhện Độc Khổng Lồ",
		Emoji:      "🕷️",
		Zone:       "Hang Động Bóng Tối",
		MinLevel:   4,
		MaxLevel:   7,
		BaseLevel:  5,
		HP:         155,
		ATK:        26,
		DEF:        9,
		CritRate:   0.14,
		DamageType: DamagePhysical,
		ExpReward:  130,
		GoldMin:    55,
		GoldMax:    88,
		Drops: []LootDrop{
			{ItemID: "mp_potion_medium", Chance: 0.22, MinQty: 1, MaxQty: 1},
			{ItemID: "shadow_dagger", Chance: 0.05, MinQty: 1, MaxQty: 1},
		},
	},

	// Tàn Tích Cổ Đại (Lv 6-10)
	"orc_berserker": {
		ID:         "orc_berserker",
		Name:       "Orc Cuồng Nộ",
		Emoji:      "👹",
		Zone:       "Tàn Tích Cổ Đại",
		MinLevel:   6,
		MaxLevel:   10,
		BaseLevel:  7,
		HP:         220,
		ATK:        34,
		DEF:        14,
		CritRate:   0.12,
		DamageType: DamagePhysical,
		ExpReward:  210,
		GoldMin:    85,
		GoldMax:    130,
		Drops: []LootDrop{
			{ItemID: "hp_potion_medium", Chance: 0.30, MinQty: 1, MaxQty: 2},
			{ItemID: "iron_plate", Chance: 0.05, MinQty: 1, MaxQty: 1},
		},
	},
	"dark_mage": {
		ID:         "dark_mage",
		Name:       "Pháp Sư Hắc Ám",
		Emoji:      "🧙",
		Zone:       "Tàn Tích Cổ Đại",
		MinLevel:   6,
		MaxLevel:   11,
		BaseLevel:  8,
		HP:         195,
		ATK:        39,
		DEF:        11,
		CritRate:   0.15,
		DamageType: DamageMagical,
		ExpReward:  235,
		GoldMin:    95,
		GoldMax:    145,
		Drops: []LootDrop{
			{ItemID: "mp_potion_medium", Chance: 0.35, MinQty: 1, MaxQty: 2},
			{ItemID: "mana_ring", Chance: 0.07, MinQty: 1, MaxQty: 1},
		},
	},
	"phantom_knight": {
		ID:         "phantom_knight",
		Name:       "Hiệp Sĩ Ma",
		Emoji:      "👻",
		Zone:       "Tàn Tích Cổ Đại",
		MinLevel:   8,
		MaxLevel:   12,
		BaseLevel:  9,
		HP:         270,
		ATK:        42,
		DEF:        18,
		CritRate:   0.14,
		DamageType: DamagePhysical,
		ExpReward:  280,
		GoldMin:    115,
		GoldMax:    170,
		Drops: []LootDrop{
			{ItemID: "iron_plate", Chance: 0.08, MinQty: 1, MaxQty: 1},
			{ItemID: "stamina_bread", Chance: 0.25, MinQty: 1, MaxQty: 1},
		},
	},

	// Đỉnh Núi Rồng (Lv 10+)
	"flame_wyrmling": {
		ID:         "flame_wyrmling",
		Name:       "Rồng Con Lửa",
		Emoji:      "🐉",
		Zone:       "Đỉnh Núi Rồng",
		MinLevel:   10,
		MaxLevel:   999,
		BaseLevel:  11,
		HP:         360,
		ATK:        52,
		DEF:        22,
		CritRate:   0.16,
		DamageType: DamageMagical,
		ExpReward:  390,
		GoldMin:    160,
		GoldMax:    240,
		Drops: []LootDrop{
			{ItemID: "hp_potion_medium", Chance: 0.40, MinQty: 1, MaxQty: 2},
			{ItemID: "mp_potion_medium", Chance: 0.30, MinQty: 1, MaxQty: 2},
		},
	},
	"ancient_golem": {
		ID:         "ancient_golem",
		Name:       "Thủ Vệ Đá Cổ Đại",
		Emoji:      "🗿",
		Zone:       "Đỉnh Núi Rồng",
		MinLevel:   10,
		MaxLevel:   999,
		BaseLevel:  12,
		HP:         430,
		ATK:        48,
		DEF:        28,
		CritRate:   0.10,
		DamageType: DamagePhysical,
		ExpReward:  430,
		GoldMin:    180,
		GoldMax:    260,
		Drops: []LootDrop{
			{ItemID: "iron_plate", Chance: 0.12, MinQty: 1, MaxQty: 1},
			{ItemID: "stamina_bread", Chance: 0.30, MinQty: 1, MaxQty: 1},
		},
	},
}

// GetMonster returns a monster definition by ID.
func GetMonster(id string) (MonsterDef, bool) {
	m, ok := monsters[id]
	return m, ok
}

// AllMonsters returns all defined monsters in canonical order.
func AllMonsters() []MonsterDef {
	out := make([]MonsterDef, 0, len(monsterOrder))
	for _, id := range monsterOrder {
		out = append(out, monsters[id])
	}
	return out
}

// MonstersForLevel returns monsters appropriate for a player's level.
// Falls back to all monsters if none match the level range.
func MonstersForLevel(level int) []MonsterDef {
	if level < 1 {
		level = 1
	}
	var out []MonsterDef
	for _, id := range monsterOrder {
		m := monsters[id]
		if level >= m.MinLevel && level <= m.MaxLevel {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return AllMonsters()
	}
	return out
}

// AllZones returns all distinct monster hunting zones in canonical progression order.
func AllZones() []string {
	seen := make(map[string]bool)
	var zones []string
	for _, id := range monsterOrder {
		z := monsters[id].Zone
		if !seen[z] {
			seen[z] = true
			zones = append(zones, z)
		}
	}
	return zones
}

// MonstersByZone returns all monsters belonging to zone.
func MonstersByZone(zone string) []MonsterDef {
	var out []MonsterDef
	for _, id := range monsterOrder {
		m := monsters[id]
		if m.Zone == zone {
			out = append(out, m)
		}
	}
	return out
}
