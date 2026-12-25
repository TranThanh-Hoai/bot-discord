package engine

import (
	"math"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

const (
	// MaxUpgradeLevel is the maximum enhancement level allowed for equipment.
	MaxUpgradeLevel = 10
	// UpgradeBonusPerLevel adds +12% base item stats per enhancement level.
	UpgradeBonusPerLevel = 0.12
)

// UpgradeSpec describes the costs and success chance to enhance an item from currentLevel to currentLevel+1.
type UpgradeSpec struct {
	CurrentLevel int
	TargetLevel  int
	GoldCost     int64
	StoneCost    int
	SuccessRate  float64
	DropOnFail   bool // drops 1 level on failure unless protection scroll is used
}

// ComputeUpgradeSpec returns enhancement requirements and probabilities for currentLevel.
func ComputeUpgradeSpec(currentLevel int) UpgradeSpec {
	if currentLevel < 0 {
		currentLevel = 0
	}
	target := currentLevel + 1
	goldCost := int64(80 + currentLevel*60 + currentLevel*currentLevel*20)
	stoneCost := 1 + currentLevel/2

	rate := 0.90 - float64(currentLevel)*0.075
	if rate < 0.25 {
		rate = 0.25
	}

	return UpgradeSpec{
		CurrentLevel: currentLevel,
		TargetLevel:  target,
		GoldCost:     goldCost,
		StoneCost:    stoneCost,
		SuccessRate:  rate,
		DropOnFail:   currentLevel >= 3,
	}
}

// RollDropRarity rolls a rarity tier for a dropped piece of equipment.
// Higher floorBonus shifts odds toward rarer tiers.
func RollDropRarity(base model.Rarity, floorBonus int, rng RNG) model.Rarity {
	if rng == nil {
		rng = DefaultRNG()
	}
	roll := rng.Float64()
	boost := math.Min(0.30, float64(floorBonus)*0.025)

	rolled := model.RarityCommon
	switch {
	case roll < 0.02+boost*0.18:
		rolled = model.RarityLegendary
	case roll < 0.08+boost*0.35:
		rolled = model.RarityEpic
	case roll < 0.22+boost*0.60:
		rolled = model.RarityRare
	case roll < 0.50+boost*0.80:
		rolled = model.RarityUncommon
	default:
		rolled = model.RarityCommon
	}

	if model.GetRarityInfo(base).Order > model.GetRarityInfo(rolled).Order {
		return base
	}
	return rolled
}

// RollSubstats generates random substat lines for an equipment item based on its rarity.
func RollSubstats(rarity model.Rarity, rng RNG) model.ItemSubstats {
	if rng == nil {
		rng = DefaultRNG()
	}
	count := model.GetRarityInfo(rarity).SubstatCount
	if count <= 0 {
		return model.ItemSubstats{}
	}

	mult := model.GetRarityInfo(rarity).StatMultiplier
	pool := []string{"hp", "mp", "atk", "def", "crit"}
	var subs model.ItemSubstats

	for i := 0; i < count && len(pool) > 0; i++ {
		idx := rng.Intn(len(pool))
		stat := pool[idx]
		pool = append(pool[:idx], pool[idx+1:]...)

		switch stat {
		case "hp":
			subs.HP += int(math.Round(float64(8+rng.Intn(14)) * mult))
		case "mp":
			subs.MP += int(math.Round(float64(6+rng.Intn(10)) * mult))
		case "atk":
			subs.ATK += int(math.Round(float64(1+rng.Intn(4)) * mult))
		case "def":
			subs.DEF += int(math.Round(float64(1+rng.Intn(3)) * mult))
		case "crit":
			subs.Crit += math.Round((0.01+rng.Float64()*0.025)*mult*1000) / 1000
		}
	}
	return subs
}

// ComputeItemBonus calculates total stats contributed by a specific inventory item
// taking into account base item stats, rarity multiplier, upgrade level, and substats.
func ComputeItemBonus(itemDef model.ItemDef, inv storage.InventoryItem) model.ItemSubstats {
	rarity := model.Rarity(inv.Rarity)
	if rarity == "" {
		rarity = itemDef.Rarity
	}
	rarityMult := model.GetRarityInfo(rarity).StatMultiplier
	upgradeMult := 1.0 + float64(inv.UpgradeLevel)*UpgradeBonusPerLevel
	totalMult := rarityMult * upgradeMult

	meta := model.ParseItemMetadata(inv.MetadataJSON)
	scaleInt := func(base int) int {
		if base <= 0 {
			return 0
		}
		return int(math.Round(float64(base) * totalMult))
	}

	return model.ItemSubstats{
		HP:   scaleInt(itemDef.BonusHP) + meta.Substats.HP,
		MP:   scaleInt(itemDef.BonusMP) + meta.Substats.MP,
		ATK:  scaleInt(itemDef.BonusATK) + meta.Substats.ATK,
		DEF:  scaleInt(itemDef.BonusDEF) + meta.Substats.DEF,
		Crit: itemDef.BonusCrit*rarityMult + meta.Substats.Crit,
	}
}

// ComputeSalvageRewards calculates the materials returned when salvaging an equipment item.
func ComputeSalvageRewards(rarity model.Rarity, upgradeLevel int, rng RNG) map[string]int {
	if rng == nil {
		rng = DefaultRNG()
	}
	out := make(map[string]int)
	switch rarity {
	case model.RarityUncommon:
		out["upgrade_stone"] = 2
	case model.RarityRare:
		out["upgrade_stone"] = 3
		if rng.Float64() < 0.35 {
			out["rare_essence"] = 1
		}
	case model.RarityEpic:
		out["upgrade_stone"] = 5
		out["rare_essence"] = 1
	case model.RarityLegendary:
		out["upgrade_stone"] = 8
		out["rare_essence"] = 2
	default:
		out["upgrade_stone"] = 1
	}
	if upgradeLevel >= 2 {
		out["upgrade_stone"] += upgradeLevel / 2
	}
	return out
}
