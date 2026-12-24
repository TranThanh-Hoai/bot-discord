package model

// ClassID identifies a playable RPG character class.
type ClassID string

const (
	ClassWarrior  ClassID = "warrior"
	ClassMage     ClassID = "mage"
	ClassAssassin ClassID = "assassin"
	ClassArcher   ClassID = "archer"
)

// DamageType distinguishes physical and magical damage calculations.
type DamageType string

const (
	DamagePhysical DamageType = "physical"
	DamageMagical  DamageType = "magical"
)

// ClassSkill describes an active combat skill available to a class.
type ClassSkill struct {
	ID             string
	Name           string
	Description    string
	MPCost         int
	Multiplier     float64
	DamageType     DamageType
	BonusCritRate  float64
	IgnoreDefRatio float64
}

// ClassDef holds base stats, per-level growth, and starter skill for a class.
type ClassDef struct {
	ID           ClassID
	Name         string
	Emoji        string
	Description  string
	DamageType   DamageType
	BaseHP       int
	BaseMP       int
	BaseATK      int
	BaseDEF      int
	BaseCritRate float64
	HPPerLevel   int
	MPPerLevel   int
	ATKPerLevel  int
	DEFPerLevel  int
	CritPerLevel float64
	StarterSkill ClassSkill
}

var classOrder = []ClassID{
	ClassWarrior,
	ClassMage,
	ClassAssassin,
	ClassArcher,
}

var classes = map[ClassID]ClassDef{
	ClassWarrior: {
		ID:           ClassWarrior,
		Name:         "Warrior",
		Emoji:        "🛡️",
		Description:  "Chiến binh cận chiến bền bỉ, HP và phòng thủ vượt trội.",
		DamageType:   DamagePhysical,
		BaseHP:       130,
		BaseMP:       30,
		BaseATK:      16,
		BaseDEF:      10,
		BaseCritRate: 0.08,
		HPPerLevel:   24,
		MPPerLevel:   5,
		ATKPerLevel:  4,
		DEFPerLevel:  3,
		CritPerLevel: 0.005,
		StarterSkill: ClassSkill{
			ID:             "whirlwind_slash",
			Name:           "Chém Xoáy",
			Description:    "Gây 155% sát thương vật lý và bỏ qua 20% phòng thủ mục tiêu.",
			MPCost:         12,
			Multiplier:     1.55,
			DamageType:     DamagePhysical,
			IgnoreDefRatio: 0.20,
		},
	},
	ClassMage: {
		ID:           ClassMage,
		Name:         "Mage",
		Emoji:        "🔮",
		Description:  "Pháp sư nguyên tố với lượng MP dồi dào và sát thương phép bùng nổ.",
		DamageType:   DamageMagical,
		BaseHP:       90,
		BaseMP:       80,
		BaseATK:      21,
		BaseDEF:      5,
		BaseCritRate: 0.10,
		HPPerLevel:   14,
		MPPerLevel:   15,
		ATKPerLevel:  5,
		DEFPerLevel:  1,
		CritPerLevel: 0.008,
		StarterSkill: ClassSkill{
			ID:          "fireball",
			Name:        "Cầu Lửa",
			Description: "Tung cầu lửa gây 185% sát thương phép xuyên giáp.",
			MPCost:      20,
			Multiplier:  1.85,
			DamageType:  DamageMagical,
		},
	},
	ClassAssassin: {
		ID:           ClassAssassin,
		Name:         "Assassin",
		Emoji:        "🗡️",
		Description:  "Sát thủ tốc độ cao với tỉ lệ chí mạng cực lớn.",
		DamageType:   DamagePhysical,
		BaseHP:       100,
		BaseMP:       45,
		BaseATK:      19,
		BaseDEF:      6,
		BaseCritRate: 0.22,
		HPPerLevel:   16,
		MPPerLevel:   8,
		ATKPerLevel:  5,
		DEFPerLevel:  2,
		CritPerLevel: 0.012,
		StarterSkill: ClassSkill{
			ID:            "shadow_strike",
			Name:          "Ám Sát",
			Description:   "Tấn công hiểm hóc gây 160% sát thương vật lý (+25% tỉ lệ chí mạng).",
			MPCost:        15,
			Multiplier:    1.60,
			DamageType:    DamagePhysical,
			BonusCritRate: 0.25,
		},
	},
	ClassArcher: {
		ID:           ClassArcher,
		Name:         "Archer",
		Emoji:        "🏹",
		Description:  "Xạ thủ linh hoạt, sát thương ổn định và chí mạng cao.",
		DamageType:   DamagePhysical,
		BaseHP:       105,
		BaseMP:       50,
		BaseATK:      18,
		BaseDEF:      7,
		BaseCritRate: 0.16,
		HPPerLevel:   18,
		MPPerLevel:   9,
		ATKPerLevel:  4,
		DEFPerLevel:  2,
		CritPerLevel: 0.010,
		StarterSkill: ClassSkill{
			ID:            "arrow_rain",
			Name:          "Mưa Tên",
			Description:   "Bắn liên hoàn gây 165% sát thương vật lý (+10% tỉ lệ chí mạng).",
			MPCost:        15,
			Multiplier:    1.65,
			DamageType:    DamagePhysical,
			BonusCritRate: 0.10,
		},
	},
}

// GetClass returns the class definition for id.
func GetClass(id ClassID) (ClassDef, bool) {
	c, ok := classes[id]
	return c, ok
}

// AllClasses returns all playable classes in canonical display order.
func AllClasses() []ClassDef {
	out := make([]ClassDef, 0, len(classOrder))
	for _, id := range classOrder {
		out = append(out, classes[id])
	}
	return out
}
