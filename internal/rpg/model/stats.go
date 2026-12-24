package model

// EffectiveStats represents a player's total combat stats including equipment bonuses.
type EffectiveStats struct {
	MaxHP     int
	MaxMP     int
	ATK       int
	DEF       int
	CritRate  float64
	BonusHP   int
	BonusMP   int
	BonusATK  int
	BonusDEF  int
	BonusCrit float64
}
