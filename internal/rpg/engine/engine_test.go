package engine

import (
	"errors"
	"testing"
	"time"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

type fixedRNG struct {
	floats []float64
	ints   []int
	fIdx   int
	iIdx   int
}

func (r *fixedRNG) Float64() float64 {
	if len(r.floats) == 0 {
		return 0.5
	}
	v := r.floats[r.fIdx%len(r.floats)]
	r.fIdx++
	return v
}

func (r *fixedRNG) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	if len(r.ints) == 0 {
		return 0
	}
	v := r.ints[r.iIdx%len(r.ints)]
	r.iIdx++
	return v % n
}

func TestNewPlayerAndLevelUp(t *testing.T) {
	p, err := NewPlayer("u1", "Arthas", model.ClassWarrior)
	if err != nil {
		t.Fatalf("NewPlayer failed: %v", err)
	}
	if p.Level != 1 || p.Gold != StartingGold || p.HP != p.MaxHP {
		t.Fatalf("unexpected initial player: %+v", p)
	}

	// Lv1->2 needs 100, Lv2->3 needs 200 (total 300). Give 350 -> level 3 with 50 EXP left.
	p.HP = 10
	p.MP = 0
	gained, err := ApplyExp(p, 350)
	if err != nil {
		t.Fatalf("ApplyExp failed: %v", err)
	}
	if gained != 2 {
		t.Fatalf("expected 2 levels gained, got %d", gained)
	}
	if p.Level != 3 || p.Exp != 50 {
		t.Fatalf("expected level 3 exp 50, got level %d exp %d", p.Level, p.Exp)
	}
	if p.HP != p.MaxHP || p.MP != p.MaxMP {
		t.Fatalf("expected HP/MP fully restored on level-up, got HP=%d/%d MP=%d/%d", p.HP, p.MaxHP, p.MP, p.MaxMP)
	}
}

func TestComputeEffectiveStats(t *testing.T) {
	p, _ := NewPlayer("u1", "Vayne", model.ClassArcher)
	items := []storage.InventoryItem{
		{ID: 1, ItemID: "wooden_sword", Equipped: true},
		{ID: 2, ItemID: "cloth_tunic", Equipped: true},
		{ID: 3, ItemID: "iron_blade", Equipped: false}, // unequipped should be ignored
	}

	stats := ComputeEffectiveStats(p, items)
	if stats.BonusATK != 4 || stats.ATK != p.ATK+4 {
		t.Fatalf("unexpected ATK stats: %+v", stats)
	}
	if stats.BonusHP != 20 || stats.BonusDEF != 3 {
		t.Fatalf("unexpected armor bonuses: %+v", stats)
	}
}

func TestEvaluateDailyStreak(t *testing.T) {
	p, _ := NewPlayer("u1", "Hero", model.ClassMage)
	day1 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	// First claim
	ev := EvaluateDaily(p, day1)
	if !ev.Eligible || ev.NewStreak != 1 || ev.Gold != 100 || ev.Stamina != 30 {
		t.Fatalf("unexpected first daily eval: %+v", ev)
	}

	// Same day claim blocked
	p.LastDailyAt = &day1
	p.DailyStreak = ev.NewStreak
	evSameDay := EvaluateDaily(p, day1.Add(3*time.Hour))
	if evSameDay.Eligible {
		t.Fatal("expected same-day daily claim to be ineligible")
	}

	// Next UTC day increments streak
	day2 := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	evDay2 := EvaluateDaily(p, day2)
	if !evDay2.Eligible || evDay2.NewStreak != 2 || evDay2.Gold != 130 || evDay2.Stamina != 35 {
		t.Fatalf("unexpected day2 eval: %+v", evDay2)
	}

	// Skipping a day resets streak to 1
	day4 := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)
	evReset := EvaluateDaily(p, day4)
	if !evReset.Eligible || evReset.NewStreak != 1 || evReset.Gold != 100 {
		t.Fatalf("expected streak reset to 1, got %+v", evReset)
	}
}

func TestCalculateDamagePhysicalVsMagicalAndCrit(t *testing.T) {
	rngNoCrit := &fixedRNG{floats: []float64{0.5, 0.99}} // variance=1.0, no crit
	physDmg, isCrit := CalculateDamage(50, 40, 1.0, model.DamagePhysical, 0, 0.1, rngNoCrit)
	if isCrit {
		t.Fatal("expected non-crit")
	}

	rngNoCrit2 := &fixedRNG{floats: []float64{0.5, 0.99}}
	magDmg, _ := CalculateDamage(50, 40, 1.0, model.DamageMagical, 0, 0.1, rngNoCrit2)
	if magDmg <= physDmg {
		t.Fatalf("expected magical damage (%d) > physical damage (%d) against armor", magDmg, physDmg)
	}

	rngCrit := &fixedRNG{floats: []float64{0.5, 0.01}} // variance=1.0, crit!
	critDmg, gotCrit := CalculateDamage(50, 40, 1.0, model.DamagePhysical, 0, 0.5, rngCrit)
	if !gotCrit || critDmg <= physDmg {
		t.Fatalf("expected crit damage (%d) > normal (%d)", critDmg, physDmg)
	}
}

func TestBattleFlowAttackSkillHealFlee(t *testing.T) {
	p, _ := NewPlayer("u1", "Kael", model.ClassMage)
	stats := ComputeEffectiveStats(p, nil)
	rng := &fixedRNG{floats: []float64{0.5, 0.99}, ints: []int{0}}
	b := NewBattle(p, stats, rng)

	if b.Status != BattleOngoing {
		t.Fatalf("expected ongoing battle, got %s", b.Status)
	}

	// Cast skill consumes MP
	mpBefore := b.PlayerMP
	if err := b.PlayerSkill(&fixedRNG{floats: []float64{0.5, 0.99}}); err != nil {
		t.Fatalf("PlayerSkill failed: %v", err)
	}
	if b.PlayerMP != mpBefore-b.Skill.MPCost {
		t.Fatalf("expected MP %d, got %d", mpBefore-b.Skill.MPCost, b.PlayerMP)
	}

	// Insufficient MP check
	b.PlayerMP = 0
	if err := b.PlayerSkill(rng); !errors.Is(err, ErrInsufficientMP) {
		t.Fatalf("expected ErrInsufficientMP, got %v", err)
	}

	// Heal in combat
	b.PlayerHP = 20
	potion, _ := model.GetItem("hp_potion_small")
	if err := b.PlayerHeal(potion, &fixedRNG{floats: []float64{0.5, 0.99}}); err != nil {
		t.Fatalf("PlayerHeal failed: %v", err)
	}
	if b.PlayerHP <= 20 {
		t.Fatalf("expected HP to increase after healing (even after counter-attack), got %d", b.PlayerHP)
	}

	// Flee succeeds when rng < 0.70
	if err := b.PlayerFlee(&fixedRNG{floats: []float64{0.2}}); err != nil {
		t.Fatalf("PlayerFlee failed: %v", err)
	}
	if b.Status != BattleFled {
		t.Fatalf("expected BattleFled, got %s", b.Status)
	}

	// Subsequent action returns ErrBattleFinished
	if err := b.PlayerAttack(rng); !errors.Is(err, ErrBattleFinished) {
		t.Fatalf("expected ErrBattleFinished, got %v", err)
	}
}

func TestBattleVictoryAndRewards(t *testing.T) {
	p, _ := NewPlayer("u1", "Slayer", model.ClassWarrior)
	stats := ComputeEffectiveStats(p, nil)
	b := NewBattle(p, stats, &fixedRNG{ints: []int{0}})
	b.MonsterHP = 1

	if err := b.PlayerAttack(&fixedRNG{floats: []float64{0.5, 0.99}}); err != nil {
		t.Fatalf("PlayerAttack failed: %v", err)
	}
	if b.Status != BattleWon {
		t.Fatalf("expected BattleWon, got %s", b.Status)
	}

	rewards := b.RollVictoryRewards(&fixedRNG{floats: []float64{0.01}, ints: []int{0}})
	if rewards.Exp != b.MonsterExpReward || rewards.Gold < b.MonsterGoldMin || rewards.Gold > b.MonsterGoldMax {
		t.Fatalf("unexpected rewards: %+v", rewards)
	}
	if len(b.MonsterDrops) > 0 && len(rewards.Drops) == 0 {
		t.Fatalf("expected drops with rng=0.01, got none")
	}
}
