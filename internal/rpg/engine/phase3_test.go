package engine

import (
	"testing"
	"time"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

func TestPhase3EquipmentSubstatsAndUpgrade(t *testing.T) {
	rng := &fixedRNG{floats: []float64{0.01, 0.5}, ints: []int{0, 1, 2, 3, 4}}
	rarity := RollDropRarity(model.RarityCommon, 5, rng)
	if model.GetRarityInfo(rarity).Order < model.GetRarityInfo(model.RarityEpic).Order {
		t.Fatalf("expected high rarity roll with rng=0.01, got %s", rarity)
	}

	subs := RollSubstats(model.RarityRare, rng)
	if subs.Summary() == "" {
		t.Fatalf("expected non-empty substats for rare item")
	}

	def, _ := model.GetItem("iron_blade")
	inv := storage.InventoryItem{
		ItemID:       "iron_blade",
		Rarity:       string(model.RarityRare),
		UpgradeLevel: 3,
		MetadataJSON: model.ItemMetadata{Substats: model.ItemSubstats{ATK: 5}}.Marshal(),
	}
	bonus := ComputeItemBonus(def, inv)
	if bonus.ATK <= def.BonusATK+5 {
		t.Fatalf("expected upgraded + rare + substat ATK > %d, got %d", def.BonusATK+5, bonus.ATK)
	}

	spec0 := ComputeUpgradeSpec(0)
	spec5 := ComputeUpgradeSpec(5)
	if spec0.DropOnFail || !spec5.DropOnFail {
		t.Fatalf("expected drop-on-fail only at high levels: +0=%v +5=%v", spec0.DropOnFail, spec5.DropOnFail)
	}
}

func TestPhase3SkillsStatusEffectsAndStaminaRegen(t *testing.T) {
	p, _ := NewPlayer("u1", "Pyro", model.ClassMage)
	p.Level = 5
	p.MP = 80
	p.MaxMP = 80
	stats := ComputeEffectiveStats(p, nil)
	b := NewBattle(p, stats, &fixedRNG{floats: []float64{0.5, 0.01}, ints: []int{0}})
	b.MonsterHP = 500

	// Cast flame_wave (Burn)
	if err := b.PlayerUseSkillByID("flame_wave", &fixedRNG{floats: []float64{0.5, 0.01}}); err != nil {
		t.Fatalf("flame_wave failed: %v", err)
	}
	if len(b.MonsterEffects) == 0 || b.MonsterEffects[0].Type != model.EffectBurn {
		t.Fatalf("expected burn effect applied, got %+v", b.MonsterEffects)
	}
	if b.SkillCooldowns["flame_wave"] <= 0 {
		t.Fatalf("expected flame_wave on cooldown, got %+v", b.SkillCooldowns)
	}

	// Casting again while on cooldown must return ErrSkillOnCooldown
	if err := b.PlayerUseSkillByID("flame_wave", nil); err != ErrSkillOnCooldown {
		t.Fatalf("expected ErrSkillOnCooldown, got %v", err)
	}

	// Cast arcane_barrier (Shield)
	if err := b.PlayerUseSkillByID("arcane_barrier", &fixedRNG{floats: []float64{0.5, 0.99}}); err != nil {
		t.Fatalf("arcane_barrier failed: %v", err)
	}
	if b.PlayerShield < 0 {
		t.Fatalf("shield should never be negative: %d", b.PlayerShield)
	}

	// Stamina regeneration (+1 per 5 minutes)
	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	p.Stamina = 50
	p.StaminaUpdatedAt = &t0
	got := RegenerateStamina(p, t0.Add(23*time.Minute))
	if got != 4 || p.Stamina != 54 {
		t.Fatalf("expected +4 stamina (54), got +%d (%d)", got, p.Stamina)
	}
}

func TestPhase3DungeonFlow(t *testing.T) {
	p, _ := NewPlayer("u1", "Climber", model.ClassWarrior)
	stats := ComputeEffectiveStats(p, nil)
	ds := NewDungeonState(p, stats, 1, &fixedRNG{ints: []int{0}})
	if ds.Stage != DungeonCombat || ds.Battle == nil {
		t.Fatalf("expected initial dungeon combat state, got %+v", ds)
	}

	ds.RollBuffChoices(&fixedRNG{ints: []int{0}})
	if len(ds.BuffChoices) != 3 {
		t.Fatalf("expected 3 buff choices, got %d", len(ds.BuffChoices))
	}
	ds.ApplyBuff(p, ds.BuffChoices[0], &fixedRNG{ints: []int{0}})
	if ds.Stage != DungeonBoss || len(ds.ActiveBuffs) != 1 {
		t.Fatalf("expected boss stage with 1 active buff, got stage=%s buffs=%d", ds.Stage, len(ds.ActiveBuffs))
	}
}
