package engine

import (
	"math"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

// DungeonStage identifies the current phase of a dungeon/tower floor run.
type DungeonStage string

const (
	DungeonCombat    DungeonStage = "combat"
	DungeonBuffEvent DungeonStage = "buff_event"
	DungeonBoss      DungeonStage = "boss"
	DungeonCleared   DungeonStage = "cleared"
	DungeonFailed    DungeonStage = "failed"
)

// DungeonState tracks a player's active Tower/Dungeon session.
type DungeonState struct {
	UserID         string
	PlayerName     string
	Floor          int
	Stage          DungeonStage
	Battle         *BattleState
	ActiveBuffs    []model.DungeonBuff
	BuffChoices    []model.DungeonBuff
	CurrentHP      int
	CurrentMP      int
	BaseStats      model.EffectiveStats
	PlayerClass    model.ClassID
	PlayerLevel    int
	ATKRatioBonus  float64
	DEFRatioBonus  float64
	CritBonus      float64
	LifestealBonus float64
}

// NewDungeonState initializes a tower run starting at floor (min 1).
func NewDungeonState(p *storage.Player, stats model.EffectiveStats, floor int, rng RNG) *DungeonState {
	if floor < 1 {
		floor = 1
	}
	ds := &DungeonState{
		UserID:      p.UserID,
		PlayerName:  p.Name,
		Floor:       floor,
		Stage:       DungeonCombat,
		CurrentHP:   stats.MaxHP,
		CurrentMP:   stats.MaxMP,
		BaseStats:   stats,
		PlayerClass: model.ClassID(p.Class),
		PlayerLevel: p.Level,
	}
	ds.Battle = ds.spawnBattle(p, false, rng)
	return ds
}

// RollBuffChoices picks up to 3 distinct Roguelike buffs for the player to choose from.
func (ds *DungeonState) RollBuffChoices(rng RNG) {
	if rng == nil {
		rng = DefaultRNG()
	}
	pool := model.AllDungeonBuffs()
	var choices []model.DungeonBuff
	for len(choices) < 3 && len(pool) > 0 {
		idx := rng.Intn(len(pool))
		choices = append(choices, pool[idx])
		pool = append(pool[:idx], pool[idx+1:]...)
	}
	ds.BuffChoices = choices
}

// ApplyBuff applies a selected Roguelike buff and advances to the floor Boss battle.
func (ds *DungeonState) ApplyBuff(p *storage.Player, buff model.DungeonBuff, rng RNG) {
	ds.ActiveBuffs = append(ds.ActiveBuffs, buff)
	ds.ATKRatioBonus += buff.ATKRatio
	ds.DEFRatioBonus += buff.DEFRatio
	ds.CritBonus += buff.CritBonus
	ds.LifestealBonus += buff.LifestealBonus

	if buff.HealRatio > 0 {
		ds.CurrentHP = min(ds.BaseStats.MaxHP, ds.CurrentHP+int(math.Round(float64(ds.BaseStats.MaxHP)*buff.HealRatio)))
		ds.CurrentMP = min(ds.BaseStats.MaxMP, ds.CurrentMP+int(math.Round(float64(ds.BaseStats.MaxMP)*0.60)))
	}

	ds.BuffChoices = nil
	ds.Stage = DungeonBoss
	ds.Battle = ds.spawnBattle(p, true, rng)
}

func (ds *DungeonState) effectiveDungeonStats() model.EffectiveStats {
	s := ds.BaseStats
	s.ATK = int(math.Round(float64(s.ATK) * (1.0 + ds.ATKRatioBonus)))
	s.DEF = int(math.Round(float64(s.DEF) * (1.0 + ds.DEFRatioBonus)))
	s.CritRate = min(MaxTotalCritRate, s.CritRate+ds.CritBonus)
	return s
}

func (ds *DungeonState) spawnBattle(p *storage.Player, isBoss bool, rng RNG) *BattleState {
	if rng == nil {
		rng = DefaultRNG()
	}
	pCopy := *p
	pCopy.HP = max(1, ds.CurrentHP)
	pCopy.MP = max(0, ds.CurrentMP)
	stats := ds.effectiveDungeonStats()

	var m model.MonsterDef
	if isBoss {
		bosses := model.TowerBosses
		m = bosses[(ds.Floor-1)%len(bosses)]
		scale := 1.0 + float64(ds.Floor-1)*0.18
		m.HP = int(math.Round(float64(m.HP) * scale))
		m.ATK = int(math.Round(float64(m.ATK) * scale))
		m.DEF = int(math.Round(float64(m.DEF) * scale))
		m.ExpReward = int64(math.Round(float64(m.ExpReward) * (1.0 + float64(ds.Floor-1)*0.15)))
		m.GoldMin = int64(math.Round(float64(m.GoldMin) * (1.0 + float64(ds.Floor-1)*0.15)))
		m.GoldMax = int64(math.Round(float64(m.GoldMax) * (1.0 + float64(ds.Floor-1)*0.15)))
	} else {
		m, _ = SpawnMonster(max(p.Level, ds.Floor+1), rng)
		m.Zone = "Tháp Cổ Đại"
		scale := 1.0 + float64(ds.Floor-1)*0.12
		m.HP = int(math.Round(float64(m.HP) * scale))
		m.ATK = int(math.Round(float64(m.ATK) * scale))
		m.DEF = int(math.Round(float64(m.DEF) * scale))
	}

	b := NewBattleWithMonster(&pCopy, stats, m, ds.Floor+1)
	b.PlayerLifesteal = ds.LifestealBonus
	return b
}
