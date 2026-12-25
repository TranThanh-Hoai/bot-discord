package engine

import (
	"fmt"
	"strings"
	"time"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

const (
	StartingGold       int64   = 50
	DefaultMaxStamina  int     = 100
	HuntStaminaCost    int     = 10
	MaxBaseCritRate    float64 = 0.75
	MaxTotalCritRate   float64 = 0.85
	MaxDailyStreakTier int     = 6
)

// NewPlayer creates a new Level 1 player initialized with base stats for classID.
func NewPlayer(userID, name string, classID model.ClassID) (*storage.Player, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("userID must not be empty")
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 24 {
		return nil, fmt.Errorf("character name must be between 2 and 24 characters")
	}

	classDef, ok := model.GetClass(classID)
	if !ok {
		return nil, fmt.Errorf("unknown class %q", classID)
	}

	now := time.Now().UTC()
	return &storage.Player{
		UserID:           userID,
		Name:             name,
		Class:            string(classDef.ID),
		Level:            1,
		Exp:              0,
		Gold:             StartingGold,
		HP:               classDef.BaseHP,
		MaxHP:            classDef.BaseHP,
		MP:               classDef.BaseMP,
		MaxMP:            classDef.BaseMP,
		ATK:              classDef.BaseATK,
		DEF:              classDef.BaseDEF,
		CritRate:         classDef.BaseCritRate,
		Stamina:          DefaultMaxStamina,
		MaxStamina:       DefaultMaxStamina,
		StaminaUpdatedAt: &now,
	}, nil
}

// ExpToNextLevel returns the EXP required to advance from level to level+1.
func ExpToNextLevel(level int) int64 {
	if level < 1 {
		level = 1
	}
	n := int64(level - 1)
	return 100 + n*75 + n*n*25
}

// ApplyExp adds gained EXP to p and performs any resulting level-ups.
// Returns the number of levels gained.
func ApplyExp(p *storage.Player, gained int64) (int, error) {
	if p == nil {
		return 0, fmt.Errorf("player is nil")
	}
	if gained <= 0 {
		return 0, nil
	}

	classDef, ok := model.GetClass(model.ClassID(p.Class))
	if !ok {
		return 0, fmt.Errorf("unknown player class %q", p.Class)
	}

	p.Exp += gained
	levelsGained := 0
	for {
		needed := ExpToNextLevel(p.Level)
		if p.Exp < needed {
			break
		}
		p.Exp -= needed
		p.Level++
		levelsGained++

		p.MaxHP += classDef.HPPerLevel
		p.MaxMP += classDef.MPPerLevel
		p.ATK += classDef.ATKPerLevel
		p.DEF += classDef.DEFPerLevel
		p.CritRate += classDef.CritPerLevel
		if p.CritRate > MaxBaseCritRate {
			p.CritRate = MaxBaseCritRate
		}
	}

	if levelsGained > 0 {
		p.HP = p.MaxHP
		p.MP = p.MaxMP
	}

	return levelsGained, nil
}

// ComputeEffectiveStats calculates total player stats including all equipped items.
func ComputeEffectiveStats(p *storage.Player, equipped []storage.InventoryItem) model.EffectiveStats {
	stats := model.EffectiveStats{
		MaxHP:    p.MaxHP,
		MaxMP:    p.MaxMP,
		ATK:      p.ATK,
		DEF:      p.DEF,
		CritRate: p.CritRate,
	}

	for _, inv := range equipped {
		if !inv.Equipped {
			continue
		}
		itemDef, ok := model.GetItem(inv.ItemID)
		if !ok {
			continue
		}
		bonus := ComputeItemBonus(itemDef, inv)
		stats.BonusHP += bonus.HP
		stats.BonusMP += bonus.MP
		stats.BonusATK += bonus.ATK
		stats.BonusDEF += bonus.DEF
		stats.BonusCrit += bonus.Crit
	}

	stats.MaxHP += stats.BonusHP
	stats.MaxMP += stats.BonusMP
	stats.ATK += stats.BonusATK
	stats.DEF += stats.BonusDEF
	stats.CritRate += stats.BonusCrit

	if p.Subclass != "" {
		if sc, ok := model.GetSubclass(model.SubclassID(p.Subclass)); ok {
			stats.MaxHP += sc.BonusHP
			stats.BonusHP += sc.BonusHP
			stats.MaxMP += sc.BonusMP
			stats.BonusMP += sc.BonusMP
			stats.ATK += sc.BonusATK
			stats.BonusATK += sc.BonusATK
			stats.DEF += sc.BonusDEF
			stats.BonusDEF += sc.BonusDEF
			stats.CritRate += sc.BonusCrit
			stats.BonusCrit += sc.BonusCrit
		}
	}

	if stats.CritRate < 0 {
		stats.CritRate = 0
	}
	if stats.CritRate > MaxTotalCritRate {
		stats.CritRate = MaxTotalCritRate
	}
	return stats
}

// ApplyPetBuff adds passive combat stat bonuses from a player's active pet.
func ApplyPetBuff(stats model.EffectiveStats, petID string, petLevel int) model.EffectiveStats {
	def, ok := model.GetPet(petID)
	if !ok {
		return stats
	}
	bonus := def.StatsAtLevel(petLevel)
	stats.MaxHP += bonus.HP
	stats.BonusHP += bonus.HP
	stats.MaxMP += bonus.MP
	stats.BonusMP += bonus.MP
	stats.ATK += bonus.ATK
	stats.BonusATK += bonus.ATK
	stats.DEF += bonus.DEF
	stats.BonusDEF += bonus.DEF
	stats.CritRate += bonus.Crit
	stats.BonusCrit += bonus.Crit
	if stats.CritRate > MaxTotalCritRate {
		stats.CritRate = MaxTotalCritRate
	}
	return stats
}

// DailyEvaluation describes whether a player can claim /daily and the rewards if eligible.
type DailyEvaluation struct {
	Eligible    bool
	NextResetAt time.Time
	NewStreak   int
	Gold        int64
	Stamina     int
}

// EvaluateDaily checks daily claim eligibility using UTC calendar dates and calculates streak rewards.
func EvaluateDaily(p *storage.Player, now time.Time) DailyEvaluation {
	nowUTC := now.UTC()
	today := utcDate(nowUTC)
	nextReset := today.AddDate(0, 0, 1)

	if p.LastDailyAt != nil {
		lastDate := utcDate(p.LastDailyAt.UTC())
		if !lastDate.Before(today) {
			return DailyEvaluation{
				Eligible:    false,
				NextResetAt: nextReset,
				NewStreak:   p.DailyStreak,
			}
		}

		yesterday := today.AddDate(0, 0, -1)
		newStreak := 1
		if lastDate.Equal(yesterday) {
			newStreak = p.DailyStreak + 1
		}
		gold, stamina := DailyReward(newStreak)
		return DailyEvaluation{
			Eligible:    true,
			NextResetAt: nextReset,
			NewStreak:   newStreak,
			Gold:        gold,
			Stamina:     stamina,
		}
	}

	gold, stamina := DailyReward(1)
	return DailyEvaluation{
		Eligible:    true,
		NextResetAt: nextReset,
		NewStreak:   1,
		Gold:        gold,
		Stamina:     stamina,
	}
}

// DailyReward returns gold and stamina rewards for the given consecutive daily streak.
func DailyReward(streak int) (gold int64, stamina int) {
	if streak < 1 {
		streak = 1
	}
	tier := streak - 1
	if tier > MaxDailyStreakTier {
		tier = MaxDailyStreakTier
	}
	gold = 100 + int64(tier)*30
	stamina = 30 + tier*5
	return gold, stamina
}

func utcDate(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
