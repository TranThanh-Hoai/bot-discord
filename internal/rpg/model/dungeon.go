package model

// DungeonBuff represents a Roguelike buff selectable between dungeon stages.
type DungeonBuff struct {
	ID             string
	Name           string
	Emoji          string
	Description    string
	ATKRatio       float64
	DEFRatio       float64
	CritBonus      float64
	LifestealBonus float64
	HealRatio      float64 // instant HP/MP restore ratio
}

var dungeonBuffs = []DungeonBuff{
	{
		ID:          "berserk_fury",
		Name:        "Cuồng Nộ",
		Emoji:       "⚔️",
		Description: "+20% ATK cho suốt chuyến leo tháp.",
		ATKRatio:    0.20,
	},
	{
		ID:          "iron_skin",
		Name:        "Da Sắt",
		Emoji:       "🛡️",
		Description: "+25% DEF cho suốt chuyến leo tháp.",
		DEFRatio:    0.25,
	},
	{
		ID:          "eagle_eye",
		Name:        "Mắt Đại Bàng",
		Emoji:       "🎯",
		Description: "+15% tỉ lệ chí mạng.",
		CritBonus:   0.15,
	},
	{
		ID:             "vampiric_edge",
		Name:           "Lưỡi Hút Máu",
		Emoji:          "🩸",
		Description:    "Hút máu 20% từ mọi đòn tấn công.",
		LifestealBonus: 0.20,
	},
	{
		ID:          "sacred_spring",
		Name:        "Suối Thánh",
		Emoji:       "💧",
		Description: "Hồi ngay 50% HP & 60% MP.",
		HealRatio:   0.50,
	},
}

// AllDungeonBuffs returns all available Roguelike buffs in the tower.
func AllDungeonBuffs() []DungeonBuff {
	out := make([]DungeonBuff, len(dungeonBuffs))
	copy(out, dungeonBuffs)
	return out
}

// GetDungeonBuff looks up a dungeon buff by ID.
func GetDungeonBuff(id string) (DungeonBuff, bool) {
	for _, b := range dungeonBuffs {
		if b.ID == id {
			return b, true
		}
	}
	return DungeonBuff{}, false
}

// TowerBosses returns Boss monster templates used on boss stages of /dungeon.
var TowerBosses = []MonsterDef{
	{
		ID:         "tower_minotaur",
		Name:       "Minotaur Thủ Tháp",
		Emoji:      "🐂",
		Zone:       "Tháp Cổ Đại (Boss)",
		BaseLevel:  3,
		HP:         180,
		ATK:        24,
		DEF:        10,
		CritRate:   0.12,
		DamageType: DamagePhysical,
		ExpReward:  160,
		GoldMin:    90,
		GoldMax:    140,
		Drops: []LootDrop{
			{ItemID: "upgrade_stone", Chance: 0.85, MinQty: 1, MaxQty: 2},
			{ItemID: "flame_blade", Chance: 0.22, MinQty: 1, MaxQty: 1},
			{ItemID: "shadow_cloak", Chance: 0.20, MinQty: 1, MaxQty: 1},
		},
	},
	{
		ID:         "tower_lich",
		Name:       "Lich Chúa Tể",
		Emoji:      "☠️",
		Zone:       "Tháp Cổ Đại (Boss)",
		BaseLevel:  6,
		HP:         280,
		ATK:        34,
		DEF:        14,
		CritRate:   0.15,
		DamageType: DamageMagical,
		ExpReward:  270,
		GoldMin:    150,
		GoldMax:    220,
		Drops: []LootDrop{
			{ItemID: "upgrade_stone", Chance: 0.90, MinQty: 2, MaxQty: 3},
			{ItemID: "rare_essence", Chance: 0.45, MinQty: 1, MaxQty: 1},
			{ItemID: "arcane_scepter", Chance: 0.20, MinQty: 1, MaxQty: 1},
			{ItemID: "phoenix_ring", Chance: 0.18, MinQty: 1, MaxQty: 1},
		},
	},
	{
		ID:         "tower_dragon_lord",
		Name:       "Hắc Long Tối Thượng",
		Emoji:      "🐲",
		Zone:       "Tháp Cổ Đại (Boss)",
		BaseLevel:  10,
		HP:         460,
		ATK:        48,
		DEF:        22,
		CritRate:   0.18,
		DamageType: DamageMagical,
		ExpReward:  450,
		GoldMin:    260,
		GoldMax:    380,
		Drops: []LootDrop{
			{ItemID: "rare_essence", Chance: 0.70, MinQty: 1, MaxQty: 2},
			{ItemID: "protection_scroll", Chance: 0.40, MinQty: 1, MaxQty: 1},
			{ItemID: "dragon_plate", Chance: 0.20, MinQty: 1, MaxQty: 1},
		},
	},
}
