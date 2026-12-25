package model

// StatusEffectType identifies a combat buff/debuff status effect.
type StatusEffectType string

const (
	EffectNone      StatusEffectType = ""
	EffectStun      StatusEffectType = "stun"
	EffectPoison    StatusEffectType = "poison"
	EffectBurn      StatusEffectType = "burn"
	EffectShield    StatusEffectType = "shield"
	EffectLifesteal StatusEffectType = "lifesteal"
)

// StatusEffectEmoji returns the display emoji for a status effect.
func StatusEffectEmoji(t StatusEffectType) string {
	switch t {
	case EffectStun:
		return "💫"
	case EffectPoison:
		return "☠️"
	case EffectBurn:
		return "🔥"
	case EffectShield:
		return "🛡️"
	case EffectLifesteal:
		return "🩸"
	default:
		return ""
	}
}

// StatusEffectLabel returns the Vietnamese label for a status effect.
func StatusEffectLabel(t StatusEffectType) string {
	switch t {
	case EffectStun:
		return "Choáng"
	case EffectPoison:
		return "Độc"
	case EffectBurn:
		return "Thiêu đốt"
	case EffectShield:
		return "Khiên"
	case EffectLifesteal:
		return "Hút máu"
	default:
		return ""
	}
}

// ActiveEffect represents a currently active status effect on a combatant.
type ActiveEffect struct {
	Type   StatusEffectType
	Turns  int
	Damage int // per-turn DoT damage for poison/burn
}

// ClassSkill describes an active combat skill available to a class.
type ClassSkill struct {
	ID             string
	Name           string
	Description    string
	UnlockLevel    int
	MPCost         int
	Cooldown       int // turns before skill can be used again
	Multiplier     float64
	DamageType     DamageType
	BonusCritRate  float64
	IgnoreDefRatio float64
	Effect         StatusEffectType
	EffectChance   float64 // 0..1 chance to apply debuff
	EffectTurns    int
	EffectPower    float64 // multiplier of caster ATK for DoT, or MaxHP ratio for Shield
	LifestealRatio float64 // fraction of damage dealt healed back to caster
}

var classSkills = map[ClassID][]ClassSkill{
	ClassWarrior: {
		{
			ID:             "whirlwind_slash",
			Name:           "Chém Xoáy",
			Description:    "155% sát thương vật lý, bỏ qua 20% DEF.",
			UnlockLevel:    1,
			MPCost:         12,
			Cooldown:       0,
			Multiplier:     1.55,
			DamageType:     DamagePhysical,
			IgnoreDefRatio: 0.20,
		},
		{
			ID:          "shield_bash",
			Name:        "Đập Khiên",
			Description: "120% sát thương vật lý, tạo Khiên 20% HP và 45% Choáng (1 lượt).",
			UnlockLevel: 3,
			MPCost:      16,
			Cooldown:    2,
			Multiplier:  1.20,
			DamageType:  DamagePhysical,
			Effect:      EffectStun,
			EffectChance: 0.45,
			EffectTurns: 1,
			EffectPower: 0.20,
		},
		{
			ID:             "blood_cleave",
			Name:           "Trảm Huyết",
			Description:    "170% sát thương vật lý, Hút máu 40% lượng damage.",
			UnlockLevel:    5,
			MPCost:         20,
			Cooldown:       3,
			Multiplier:     1.70,
			DamageType:     DamagePhysical,
			LifestealRatio: 0.40,
		},
		{
			ID:             "titan_breaker",
			Name:           "Phá Thiên Trảm",
			Description:    "235% sát thương vật lý, bỏ qua 35% DEF, 50% Choáng.",
			UnlockLevel:    8,
			MPCost:         28,
			Cooldown:       4,
			Multiplier:     2.35,
			DamageType:     DamagePhysical,
			IgnoreDefRatio: 0.35,
			Effect:         EffectStun,
			EffectChance:   0.50,
			EffectTurns:    1,
		},
	},
	ClassMage: {
		{
			ID:          "fireball",
			Name:        "Cầu Lửa",
			Description: "185% sát thương phép xuyên giáp.",
			UnlockLevel: 1,
			MPCost:      20,
			Cooldown:    0,
			Multiplier:  1.85,
			DamageType:  DamageMagical,
		},
		{
			ID:           "flame_wave",
			Name:         "Sóng Hỏa Ngục",
			Description:  "155% sát thương phép, Thiêu đốt 3 lượt.",
			UnlockLevel:  3,
			MPCost:       24,
			Cooldown:     2,
			Multiplier:   1.55,
			DamageType:   DamageMagical,
			Effect:       EffectBurn,
			EffectChance: 0.85,
			EffectTurns:  3,
			EffectPower:  0.35,
		},
		{
			ID:          "arcane_barrier",
			Name:        "Kết Giới Ma Pháp",
			Description: "130% sát thương phép và tạo Khiên hấp thụ 35% HP.",
			UnlockLevel: 5,
			MPCost:      22,
			Cooldown:    3,
			Multiplier:  1.30,
			DamageType:  DamageMagical,
			Effect:      EffectShield,
			EffectTurns: 2,
			EffectPower: 0.35,
		},
		{
			ID:           "meteor_strike",
			Name:         "Thiên Thạch",
			Description:  "250% sát thương phép, Thiêu đốt mạnh 3 lượt.",
			UnlockLevel:  8,
			MPCost:       36,
			Cooldown:     4,
			Multiplier:   2.50,
			DamageType:   DamageMagical,
			Effect:       EffectBurn,
			EffectChance: 1.0,
			EffectTurns:  3,
			EffectPower:  0.50,
		},
	},
	ClassAssassin: {
		{
			ID:            "shadow_strike",
			Name:          "Ám Sát",
			Description:   "160% sát thương vật lý (+25% CRIT).",
			UnlockLevel:   1,
			MPCost:        15,
			Cooldown:      0,
			Multiplier:    1.60,
			DamageType:    DamagePhysical,
			BonusCritRate: 0.25,
		},
		{
			ID:           "venom_blade",
			Name:         "Lưỡi Độc",
			Description:  "140% sát thương vật lý, trúng Độc 3 lượt.",
			UnlockLevel:  3,
			MPCost:       18,
			Cooldown:     2,
			Multiplier:   1.40,
			DamageType:   DamagePhysical,
			Effect:       EffectPoison,
			EffectChance: 0.85,
			EffectTurns:  3,
			EffectPower:  0.38,
		},
		{
			ID:             "night_siphon",
			Name:           "Huyết Ảnh",
			Description:    "165% sát thương vật lý (+20% CRIT), Hút máu 45%.",
			UnlockLevel:    5,
			MPCost:         22,
			Cooldown:       3,
			Multiplier:     1.65,
			DamageType:     DamagePhysical,
			BonusCritRate:  0.20,
			LifestealRatio: 0.45,
		},
		{
			ID:             "death_mark",
			Name:           "Tử Ấn",
			Description:    "240% sát thương vật lý (+35% CRIT), bỏ qua 30% DEF.",
			UnlockLevel:    8,
			MPCost:         30,
			Cooldown:       4,
			Multiplier:     2.40,
			DamageType:     DamagePhysical,
			BonusCritRate:  0.35,
			IgnoreDefRatio: 0.30,
		},
	},
	ClassArcher: {
		{
			ID:            "arrow_rain",
			Name:          "Mưa Tên",
			Description:   "165% sát thương vật lý (+10% CRIT).",
			UnlockLevel:   1,
			MPCost:        15,
			Cooldown:      0,
			Multiplier:    1.65,
			DamageType:    DamagePhysical,
			BonusCritRate: 0.10,
		},
		{
			ID:           "poison_arrow",
			Name:         "Tên Độc",
			Description:  "145% sát thương vật lý, trúng Độc 3 lượt.",
			UnlockLevel:  3,
			MPCost:       18,
			Cooldown:     2,
			Multiplier:   1.45,
			DamageType:   DamagePhysical,
			Effect:       EffectPoison,
			EffectChance: 0.80,
			EffectTurns:  3,
			EffectPower:  0.32,
		},
		{
			ID:           "pinning_shot",
			Name:         "Mũi Tên Choáng",
			Description:  "160% sát thương vật lý, 55% Choáng 1 lượt.",
			UnlockLevel:  5,
			MPCost:       22,
			Cooldown:     3,
			Multiplier:   1.60,
			DamageType:   DamagePhysical,
			Effect:       EffectStun,
			EffectChance: 0.55,
			EffectTurns:  1,
		},
		{
			ID:             "phoenix_arrow",
			Name:           "Tiễn Phượng Hoàng",
			Description:    "235% sát thương phép (+20% CRIT), Thiêu đốt 3 lượt.",
			UnlockLevel:    8,
			MPCost:         32,
			Cooldown:       4,
			Multiplier:     2.35,
			DamageType:     DamageMagical,
			BonusCritRate:  0.20,
			Effect:         EffectBurn,
			EffectChance:   0.90,
			EffectTurns:    3,
			EffectPower:    0.45,
		},
	},
}

// ClassSkills returns all skills defined for a class.
func ClassSkills(classID ClassID) []ClassSkill {
	skills := classSkills[classID]
	out := make([]ClassSkill, len(skills))
	copy(out, skills)
	return out
}

// UnlockedSkills returns skills usable by a player of classID at level.
func UnlockedSkills(classID ClassID, level int) []ClassSkill {
	return UnlockedSkillsWithSubclass(classID, "", level)
}

// UnlockedSkillsWithSubclass returns base unlocked skills plus the player's subclass skill (if advanced).
func UnlockedSkillsWithSubclass(classID ClassID, subclassID SubclassID, level int) []ClassSkill {
	var out []ClassSkill
	for _, sk := range classSkills[classID] {
		if level >= sk.UnlockLevel {
			out = append(out, sk)
		}
	}
	if subclassID != "" {
		if sc, ok := GetSubclass(subclassID); ok && sc.BaseClass == classID && level >= sc.Skill.UnlockLevel {
			out = append(out, sc.Skill)
		}
	}
	if len(out) == 0 && len(classSkills[classID]) > 0 {
		out = append(out, classSkills[classID][0])
	}
	return out
}

// GetSkill finds a class skill (including subclass signature skills) by ID.
// Prefer GetSkillForBuild when checking whether a specific player is allowed to cast a skill.
func GetSkill(classID ClassID, skillID string) (ClassSkill, bool) {
	for _, sk := range classSkills[classID] {
		if sk.ID == skillID {
			return sk, true
		}
	}
	for _, sc := range SubclassesForClass(classID) {
		if sc.Skill.ID == skillID {
			return sc.Skill, true
		}
	}
	return ClassSkill{}, false
}

// GetSkillForBuild returns a skill only if it belongs to classID's base kit
// or to the player's chosen subclassID's signature skill.
func GetSkillForBuild(classID ClassID, subclassID SubclassID, skillID string) (ClassSkill, bool) {
	for _, sk := range classSkills[classID] {
		if sk.ID == skillID {
			return sk, true
		}
	}
	if subclassID != "" {
		if sc, ok := GetSubclass(subclassID); ok && sc.BaseClass == classID && sc.Skill.ID == skillID {
			return sc.Skill, true
		}
	}
	return ClassSkill{}, false
}
