package model

// MaxPetLevel is the maximum level a companion pet can reach.
const MaxPetLevel = 10

// PetDef defines a collectible companion pet granting passive combat bonuses.
type PetDef struct {
	ID          string
	Name        string
	Emoji       string
	Description string
	CostGold    int64
	BaseHP      int
	BaseMP      int
	BaseATK     int
	BaseDEF     int
	BaseCrit    float64
	HPPerLevel  int
	MPPerLevel  int
	ATKPerLevel int
	DEFPerLevel int
	CritPerLvl  float64
}

var petOrder = []string{
	"wolf_pup",
	"fire_sprite",
	"mini_golem",
	"shadow_cat",
}

var pets = map[string]PetDef{
	"wolf_pup": {
		ID:          "wolf_pup",
		Name:        "Sói Con Trung Thành",
		Emoji:       "🐺",
		Description: "Bạn đồng hành cân bằng tăng ATK và HP.",
		CostGold:    300,
		BaseHP:      15,
		BaseATK:     4,
		HPPerLevel:  6,
		ATKPerLevel: 2,
	},
	"fire_sprite": {
		ID:          "fire_sprite",
		Name:        "Tinh Linh Lửa",
		Emoji:       "🔥",
		Description: "Tăng mạnh sát thương tấn công và MP.",
		CostGold:    450,
		BaseMP:      15,
		BaseATK:     6,
		MPPerLevel:  6,
		ATKPerLevel: 3,
	},
	"mini_golem": {
		ID:          "mini_golem",
		Name:        "Tiểu Golem Đá",
		Emoji:       "🪨",
		Description: "Lá chắn di động tăng HP và phòng thủ.",
		CostGold:    450,
		BaseHP:      30,
		BaseDEF:     4,
		HPPerLevel:  12,
		DEFPerLevel: 2,
	},
	"shadow_cat": {
		ID:          "shadow_cat",
		Name:        "Mèo Bóng Đêm",
		Emoji:       "🐈‍⬛",
		Description: "Linh hoạt và sắc bén, tăng tỉ lệ chí mạng.",
		CostGold:    550,
		BaseATK:     4,
		BaseCrit:    0.04,
		ATKPerLevel: 2,
		CritPerLvl:  0.008,
	},
}

// GetPet returns a pet definition by ID.
func GetPet(id string) (PetDef, bool) {
	p, ok := pets[id]
	return p, ok
}

// AllPets returns all pet definitions in display order.
func AllPets() []PetDef {
	out := make([]PetDef, 0, len(petOrder))
	for _, id := range petOrder {
		out = append(out, pets[id])
	}
	return out
}

// StatsAtLevel calculates passive bonuses granted by a pet at level (1..MaxPetLevel).
func (p PetDef) StatsAtLevel(level int) ItemSubstats {
	if level < 1 {
		level = 1
	}
	if level > MaxPetLevel {
		level = MaxPetLevel
	}
	n := level - 1
	return ItemSubstats{
		HP:   p.BaseHP + p.HPPerLevel*n,
		MP:   p.BaseMP + p.MPPerLevel*n,
		ATK:  p.BaseATK + p.ATKPerLevel*n,
		DEF:  p.BaseDEF + p.DEFPerLevel*n,
		Crit: p.BaseCrit + p.CritPerLvl*float64(n),
	}
}

// PetExpToNextLevel returns EXP needed for a pet to advance from level to level+1.
func PetExpToNextLevel(level int) int64 {
	if level < 1 {
		level = 1
	}
	return int64(80 + (level-1)*60)
}
