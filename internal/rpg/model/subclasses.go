package model

// SubclassAdvanceLevel is the minimum level required to advance into a subclass.
const SubclassAdvanceLevel = 10

// SubclassID identifies an advanced job specialization.
type SubclassID string

const (
	SubclassPaladin      SubclassID = "paladin"
	SubclassBerserker    SubclassID = "berserker"
	SubclassPyromancer   SubclassID = "pyromancer"
	SubclassArchmage     SubclassID = "archmage"
	SubclassShadowblade  SubclassID = "shadowblade"
	SubclassVenomancer   SubclassID = "venomancer"
	SubclassRanger       SubclassID = "ranger"
	SubclassArcaneArcher SubclassID = "arcane_archer"
)

// SubclassDef defines passive bonuses and the signature skill for an advanced job.
type SubclassDef struct {
	ID          SubclassID
	BaseClass   ClassID
	Name        string
	Emoji       string
	Description string
	BonusHP     int
	BonusMP     int
	BonusATK    int
	BonusDEF    int
	BonusCrit   float64
	Skill       ClassSkill
}

var subclassOrder = []SubclassID{
	SubclassPaladin, SubclassBerserker,
	SubclassPyromancer, SubclassArchmage,
	SubclassShadowblade, SubclassVenomancer,
	SubclassRanger, SubclassArcaneArcher,
}

var subclasses = map[SubclassID]SubclassDef{
	SubclassPaladin: {
		ID:          SubclassPaladin,
		BaseClass:   ClassWarrior,
		Name:        "Paladin",
		Emoji:       "✝️",
		Description: "Hiệp sĩ thánh quang bền bỉ, chuyên khiên chắn và phòng thủ.",
		BonusHP:     65,
		BonusDEF:    8,
		Skill: ClassSkill{
			ID:          "aegis_light",
			Name:        "Thánh Quang Hộ Thể",
			Description: "180% sát thương phép, tạo Khiên 40% HP tối đa.",
			UnlockLevel: SubclassAdvanceLevel,
			MPCost:      26,
			Cooldown:    3,
			Multiplier:  1.80,
			DamageType:  DamageMagical,
			Effect:      EffectShield,
			EffectTurns: 2,
			EffectPower: 0.40,
		},
	},
	SubclassBerserker: {
		ID:          SubclassBerserker,
		BaseClass:   ClassWarrior,
		Name:        "Berserker",
		Emoji:       "🪓",
		Description: "Chiến binh cuồng nộ, sát thương bùng nổ và hút máu mạnh.",
		BonusHP:     25,
		BonusATK:    12,
		BonusCrit:   0.04,
		Skill: ClassSkill{
			ID:             "blood_frenzy",
			Name:           "Cuồng Huyết Trảm",
			Description:    "260% sát thương vật lý, Hút máu 50% sát thương.",
			UnlockLevel:    SubclassAdvanceLevel,
			MPCost:         28,
			Cooldown:       3,
			Multiplier:     2.60,
			DamageType:     DamagePhysical,
			LifestealRatio: 0.50,
		},
	},
	SubclassPyromancer: {
		ID:          SubclassPyromancer,
		BaseClass:   ClassMage,
		Name:        "Pyromancer",
		Emoji:       "🌋",
		Description: "Bậc thầy hỏa thuật thiêu rụi kẻ thù với sát thương DoT cực lớn.",
		BonusATK:    13,
		BonusMP:     25,
		Skill: ClassSkill{
			ID:           "inferno_cataclysm",
			Name:         "Đại Hỏa Ngục",
			Description:  "275% sát thương phép, Thiêu đốt mạnh 3 lượt.",
			UnlockLevel:  SubclassAdvanceLevel,
			MPCost:       34,
			Cooldown:     3,
			Multiplier:   2.75,
			DamageType:   DamageMagical,
			Effect:       EffectBurn,
			EffectChance: 1.0,
			EffectTurns:  3,
			EffectPower:  0.65,
		},
	},
	SubclassArchmage: {
		ID:          SubclassArchmage,
		BaseClass:   ClassMage,
		Name:        "Archmage",
		Emoji:       "🌌",
		Description: "Đại pháp sư với nguồn MP vô tận và chí mạng phép thuật cao.",
		BonusMP:     60,
		BonusATK:    8,
		BonusCrit:   0.07,
		Skill: ClassSkill{
			ID:            "astral_burst",
			Name:          "Tinh Tú Bùng Nổ",
			Description:   "270% sát thương phép (+30% CRIT) xuyên giáp.",
			UnlockLevel:   SubclassAdvanceLevel,
			MPCost:        32,
			Cooldown:      3,
			Multiplier:    2.70,
			DamageType:    DamageMagical,
			BonusCritRate: 0.30,
		},
	},
	SubclassShadowblade: {
		ID:          SubclassShadowblade,
		BaseClass:   ClassAssassin,
		Name:        "Shadowblade",
		Emoji:       "🌑",
		Description: "Kiếm khách bóng đêm chuyên chí mạng và xuyên giáp tuyệt đối.",
		BonusATK:    10,
		BonusCrit:   0.09,
		Skill: ClassSkill{
			ID:             "eclipse_execution",
			Name:           "Nhật Thực Trảm",
			Description:    "265% sát thương vật lý (+40% CRIT), bỏ qua 45% DEF.",
			UnlockLevel:    SubclassAdvanceLevel,
			MPCost:         28,
			Cooldown:       3,
			Multiplier:     2.65,
			DamageType:     DamagePhysical,
			BonusCritRate:  0.40,
			IgnoreDefRatio: 0.45,
		},
	},
	SubclassVenomancer: {
		ID:          SubclassVenomancer,
		BaseClass:   ClassAssassin,
		Name:        "Venomancer",
		Emoji:       "🐍",
		Description: "Độc sư ám ảnh khiến mục tiêu suy kiệt nhanh chóng.",
		BonusATK:    11,
		BonusHP:     25,
		BonusCrit:   0.04,
		Skill: ClassSkill{
			ID:             "plague_fang",
			Name:           "Nanh Độc Tuyệt Mệnh",
			Description:    "220% sát thương vật lý, Độc cực mạnh 4 lượt & Hút máu 25%.",
			UnlockLevel:    SubclassAdvanceLevel,
			MPCost:         26,
			Cooldown:       3,
			Multiplier:     2.20,
			DamageType:     DamagePhysical,
			Effect:         EffectPoison,
			EffectChance:   1.0,
			EffectTurns:    4,
			EffectPower:    0.60,
			LifestealRatio: 0.25,
		},
	},
	SubclassRanger: {
		ID:          SubclassRanger,
		BaseClass:   ClassArcher,
		Name:        "Ranger",
		Emoji:       "🦅",
		Description: "Thợ săn tối thượng với khả năng khống chế và chí mạng ổn định.",
		BonusATK:    9,
		BonusHP:     30,
		BonusCrit:   0.07,
		Skill: ClassSkill{
			ID:           "tempest_shot",
			Name:         "Mũi Tên Bão Táp",
			Description:  "250% sát thương vật lý (+25% CRIT), 70% Choáng 1 lượt.",
			UnlockLevel:  SubclassAdvanceLevel,
			MPCost:       28,
			Cooldown:     3,
			Multiplier:   2.50,
			DamageType:   DamagePhysical,
			BonusCritRate: 0.25,
			Effect:       EffectStun,
			EffectChance: 0.70,
			EffectTurns:  1,
		},
	},
	SubclassArcaneArcher: {
		ID:          SubclassArcaneArcher,
		BaseClass:   ClassArcher,
		Name:        "Arcane Archer",
		Emoji:       "🌠",
		Description: "Cung thủ ma pháp kết hợp tiễn thuật và nguyên tố lửa.",
		BonusATK:    10,
		BonusMP:     35,
		BonusCrit:   0.05,
		Skill: ClassSkill{
			ID:            "starlight_volley",
			Name:          "Mưa Sao Băng",
			Description:   "265% sát thương phép (+20% CRIT), Thiêu đốt 3 lượt.",
			UnlockLevel:   SubclassAdvanceLevel,
			MPCost:        32,
			Cooldown:      3,
			Multiplier:    2.65,
			DamageType:    DamageMagical,
			BonusCritRate: 0.20,
			Effect:        EffectBurn,
			EffectChance:  0.95,
			EffectTurns:   3,
			EffectPower:   0.55,
		},
	},
}

// GetSubclass returns the subclass definition by ID.
func GetSubclass(id SubclassID) (SubclassDef, bool) {
	sc, ok := subclasses[id]
	return sc, ok
}

// SubclassesForClass returns the 2 available advanced subclasses for a base class.
func SubclassesForClass(base ClassID) []SubclassDef {
	var out []SubclassDef
	for _, id := range subclassOrder {
		sc := subclasses[id]
		if sc.BaseClass == base {
			out = append(out, sc)
		}
	}
	return out
}
