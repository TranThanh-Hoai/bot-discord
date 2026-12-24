package engine

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

const (
	maxBattleLogLines = 6
	fleeSuccessChance = 0.70
	critMultiplier    = 1.50
	magicalDefFactor  = 0.65
)

var (
	// ErrBattleFinished is returned when attempting an action on a completed battle.
	ErrBattleFinished = errors.New("battle is already finished")
	// ErrInsufficientMP is returned when the player lacks MP to cast their skill.
	ErrInsufficientMP = errors.New("not enough MP for skill")
	// ErrInvalidConsumable is returned when an item cannot be used to heal in battle.
	ErrInvalidConsumable = errors.New("item is not a healing consumable")
)

// RNG abstracts randomness for deterministic testing.
type RNG interface {
	Float64() float64
	Intn(n int) int
}

type defaultRNG struct{}

func (defaultRNG) Float64() float64 { return rand.Float64() }
func (defaultRNG) Intn(n int) int   { return rand.IntN(n) }

// DefaultRNG returns a process-wide concurrency-safe math/rand/v2 RNG.
func DefaultRNG() RNG {
	return defaultRNG{}
}

// BattleStatus tracks the lifecycle state of a turn-based combat encounter.
type BattleStatus string

const (
	BattleOngoing BattleStatus = "ongoing"
	BattleWon     BattleStatus = "won"
	BattleLost    BattleStatus = "lost"
	BattleFled    BattleStatus = "fled"
)

// BattleState holds all mutable state for an active PvE battle session.
type BattleState struct {
	PlayerUserID string
	PlayerName   string
	PlayerClass  model.ClassID
	PlayerLevel  int
	PlayerHP     int
	PlayerMaxHP  int
	PlayerMP     int
	PlayerMaxMP  int
	PlayerATK    int
	PlayerDEF    int
	PlayerCrit   float64
	PlayerDmgTyp model.DamageType
	Skill        model.ClassSkill

	MonsterID         string
	MonsterName       string
	MonsterEmoji      string
	MonsterZone       string
	MonsterLevel      int
	MonsterHP         int
	MonsterMaxHP      int
	MonsterATK        int
	MonsterDEF        int
	MonsterCrit       float64
	MonsterDamageType model.DamageType
	MonsterExpReward  int64
	MonsterGoldMin    int64
	MonsterGoldMax    int64
	MonsterDrops      []model.LootDrop

	Turn   int
	Log    []string
	Status BattleStatus
}

// DroppedItem represents an item looted upon winning a battle.
type DroppedItem struct {
	Item     model.ItemDef
	Quantity int
}

// VictoryReward summarizes EXP, gold, and item drops awarded after victory.
type VictoryReward struct {
	Exp   int64
	Gold  int64
	Drops []DroppedItem
}

// SpawnMonster selects and scales a monster appropriate for playerLevel.
func SpawnMonster(playerLevel int, rng RNG) (model.MonsterDef, int) {
	if rng == nil {
		rng = DefaultRNG()
	}
	if playerLevel < 1 {
		playerLevel = 1
	}

	pool := model.MonstersForLevel(playerLevel)
	m := pool[rng.Intn(len(pool))]

	monsterLevel := m.BaseLevel
	if playerLevel > m.BaseLevel {
		monsterLevel = playerLevel
		delta := float64(playerLevel - m.BaseLevel)
		scale := 1.0 + delta*0.12
		m.HP = int(math.Round(float64(m.HP) * scale))
		m.ATK = int(math.Round(float64(m.ATK) * scale))
		m.DEF = int(math.Round(float64(m.DEF) * scale))
		m.ExpReward = int64(math.Round(float64(m.ExpReward) * (1.0 + delta*0.10)))
		m.GoldMin = int64(math.Round(float64(m.GoldMin) * (1.0 + delta*0.08)))
		m.GoldMax = int64(math.Round(float64(m.GoldMax) * (1.0 + delta*0.08)))
	}
	return m, monsterLevel
}

// NewBattle initializes a new turn-based encounter for player p.
func NewBattle(p *storage.Player, stats model.EffectiveStats, rng RNG) *BattleState {
	if rng == nil {
		rng = DefaultRNG()
	}

	classDef, ok := model.GetClass(model.ClassID(p.Class))
	if !ok {
		classDef, _ = model.GetClass(model.ClassWarrior)
	}

	m, mLevel := SpawnMonster(p.Level, rng)

	hp := p.HP
	if hp <= 0 {
		hp = max(1, stats.MaxHP/2)
	}
	if hp > stats.MaxHP {
		hp = stats.MaxHP
	}
	mp := p.MP
	if mp < 0 {
		mp = 0
	}
	if mp > stats.MaxMP {
		mp = stats.MaxMP
	}

	b := &BattleState{
		PlayerUserID:      p.UserID,
		PlayerName:        p.Name,
		PlayerClass:       classDef.ID,
		PlayerLevel:       p.Level,
		PlayerHP:          hp,
		PlayerMaxHP:       stats.MaxHP,
		PlayerMP:          mp,
		PlayerMaxMP:       stats.MaxMP,
		PlayerATK:         stats.ATK,
		PlayerDEF:         stats.DEF,
		PlayerCrit:        stats.CritRate,
		PlayerDmgTyp:      classDef.DamageType,
		Skill:             classDef.StarterSkill,
		MonsterID:         m.ID,
		MonsterName:       m.Name,
		MonsterEmoji:      m.Emoji,
		MonsterZone:       m.Zone,
		MonsterLevel:      mLevel,
		MonsterHP:         m.HP,
		MonsterMaxHP:      m.HP,
		MonsterATK:        m.ATK,
		MonsterDEF:        m.DEF,
		MonsterCrit:       m.CritRate,
		MonsterDamageType: m.DamageType,
		MonsterExpReward:  m.ExpReward,
		MonsterGoldMin:    m.GoldMin,
		MonsterGoldMax:    m.GoldMax,
		MonsterDrops:      m.Drops,
		Turn:              1,
		Status:            BattleOngoing,
	}
	b.appendLog(fmt.Sprintf("%s **%s (Lv.%d)** xuất hiện tại *%s*!", m.Emoji, m.Name, mLevel, m.Zone))
	return b
}

// CalculateDamage computes physical or magical damage with defense mitigation, variance, and critical hits.
func CalculateDamage(
	atk int,
	def int,
	multiplier float64,
	dmgType model.DamageType,
	ignoreDefRatio float64,
	critRate float64,
	rng RNG,
) (damage int, isCrit bool) {
	if rng == nil {
		rng = DefaultRNG()
	}
	if atk < 1 {
		atk = 1
	}
	if multiplier <= 0 {
		multiplier = 1.0
	}

	effDef := float64(def) * (1.0 - ignoreDefRatio)
	if dmgType == model.DamageMagical {
		effDef *= magicalDefFactor
	}
	if effDef < 0 {
		effDef = 0
	}

	mitigation := 100.0 / (100.0 + effDef*2.5)
	variance := 0.90 + rng.Float64()*0.20
	raw := float64(atk) * multiplier * mitigation * variance

	if critRate > 0 && rng.Float64() < critRate {
		isCrit = true
		raw *= critMultiplier
	}

	damage = int(math.Round(raw))
	if damage < 1 {
		damage = 1
	}
	return damage, isCrit
}

// PlayerAttack executes a basic attack turn followed by a monster counter-attack if it survives.
func (b *BattleState) PlayerAttack(rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	dmg, crit := CalculateDamage(b.PlayerATK, b.MonsterDEF, 1.0, b.PlayerDmgTyp, 0, b.PlayerCrit, rng)
	b.MonsterHP = max(0, b.MonsterHP-dmg)

	if crit {
		b.appendLog(fmt.Sprintf("💥 **%s** đánh chí mạng gây **%d** sát thương!", b.PlayerName, dmg))
	} else {
		b.appendLog(fmt.Sprintf("⚔️ **%s** tấn công gây **%d** sát thương.", b.PlayerName, dmg))
	}

	if b.MonsterHP == 0 {
		b.Status = BattleWon
		b.appendLog(fmt.Sprintf("🏆 %s **%s** đã bị hạ gục!", b.MonsterEmoji, b.MonsterName))
		return nil
	}

	b.monsterCounterAttack(rng)
	b.Turn++
	return nil
}

// PlayerSkill casts the player's class skill if MP is sufficient, followed by a monster counter-attack.
func (b *BattleState) PlayerSkill(rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	if b.PlayerMP < b.Skill.MPCost {
		return ErrInsufficientMP
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	b.PlayerMP -= b.Skill.MPCost
	critRate := min(MaxTotalCritRate, b.PlayerCrit+b.Skill.BonusCritRate)
	dmg, crit := CalculateDamage(
		b.PlayerATK,
		b.MonsterDEF,
		b.Skill.Multiplier,
		b.Skill.DamageType,
		b.Skill.IgnoreDefRatio,
		critRate,
		rng,
	)
	b.MonsterHP = max(0, b.MonsterHP-dmg)

	if crit {
		b.appendLog(fmt.Sprintf("✨💥 **%s** tung **%s** CHÍ MẠNG gây **%d** sát thương! (-%d MP)", b.PlayerName, b.Skill.Name, dmg, b.Skill.MPCost))
	} else {
		b.appendLog(fmt.Sprintf("✨ **%s** tung **%s** gây **%d** sát thương! (-%d MP)", b.PlayerName, b.Skill.Name, dmg, b.Skill.MPCost))
	}

	if b.MonsterHP == 0 {
		b.Status = BattleWon
		b.appendLog(fmt.Sprintf("🏆 %s **%s** đã bị hạ gục!", b.MonsterEmoji, b.MonsterName))
		return nil
	}

	b.monsterCounterAttack(rng)
	b.Turn++
	return nil
}

// PlayerHeal consumes a healing item in combat, restores HP/MP, and lets the monster counter-attack.
func (b *BattleState) PlayerHeal(item model.ItemDef, rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	if !item.IsConsumable() || (item.HealHP <= 0 && item.HealMP <= 0) {
		return ErrInvalidConsumable
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	healedHP := 0
	if item.HealHP > 0 {
		before := b.PlayerHP
		b.PlayerHP = min(b.PlayerMaxHP, b.PlayerHP+item.HealHP)
		healedHP = b.PlayerHP - before
	}
	healedMP := 0
	if item.HealMP > 0 {
		before := b.PlayerMP
		b.PlayerMP = min(b.PlayerMaxMP, b.PlayerMP+item.HealMP)
		healedMP = b.PlayerMP - before
	}

	switch {
	case healedHP > 0 && healedMP > 0:
		b.appendLog(fmt.Sprintf("%s **%s** dùng **%s**, hồi **+%d HP** và **+%d MP**.", item.Emoji, b.PlayerName, item.Name, healedHP, healedMP))
	case healedHP > 0:
		b.appendLog(fmt.Sprintf("%s **%s** dùng **%s**, hồi **+%d HP**.", item.Emoji, b.PlayerName, item.Name, healedHP))
	case healedMP > 0:
		b.appendLog(fmt.Sprintf("%s **%s** dùng **%s**, hồi **+%d MP**.", item.Emoji, b.PlayerName, item.Name, healedMP))
	default:
		b.appendLog(fmt.Sprintf("%s **%s** dùng **%s** (HP/MP đã đầy).", item.Emoji, b.PlayerName, item.Name))
	}

	b.monsterCounterAttack(rng)
	b.Turn++
	return nil
}

// PlayerFlee attempts to escape from battle. On failure, the monster attacks.
func (b *BattleState) PlayerFlee(rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	if rng.Float64() < fleeSuccessChance {
		b.Status = BattleFled
		b.appendLog(fmt.Sprintf("🏃 **%s** đã rút lui an toàn!", b.PlayerName))
		return nil
	}

	b.appendLog(fmt.Sprintf("🏃 **%s** chạy trốn thất bại!", b.PlayerName))
	b.monsterCounterAttack(rng)
	b.Turn++
	return nil
}

// RollVictoryRewards rolls gold and item drops for a won battle.
func (b *BattleState) RollVictoryRewards(rng RNG) VictoryReward {
	if rng == nil {
		rng = DefaultRNG()
	}

	gold := b.MonsterGoldMin
	if b.MonsterGoldMax > b.MonsterGoldMin {
		gold += int64(rng.Intn(int(b.MonsterGoldMax-b.MonsterGoldMin) + 1))
	}

	var drops []DroppedItem
	for _, d := range b.MonsterDrops {
		if rng.Float64() < d.Chance {
			itemDef, ok := model.GetItem(d.ItemID)
			if !ok {
				continue
			}
			qty := d.MinQty
			if d.MaxQty > d.MinQty {
				qty += rng.Intn(d.MaxQty - d.MinQty + 1)
			}
			drops = append(drops, DroppedItem{
				Item:     itemDef,
				Quantity: qty,
			})
		}
	}

	return VictoryReward{
		Exp:   b.MonsterExpReward,
		Gold:  gold,
		Drops: drops,
	}
}

func (b *BattleState) monsterCounterAttack(rng RNG) {
	dmg, crit := CalculateDamage(b.MonsterATK, b.PlayerDEF, 1.0, b.MonsterDamageType, 0, b.MonsterCrit, rng)
	b.PlayerHP = max(0, b.PlayerHP-dmg)

	if crit {
		b.appendLog(fmt.Sprintf("💢 %s **%s** phản công CHÍ MẠNG gây **%d** sát thương!", b.MonsterEmoji, b.MonsterName, dmg))
	} else {
		b.appendLog(fmt.Sprintf("🐾 %s **%s** phản công gây **%d** sát thương.", b.MonsterEmoji, b.MonsterName, dmg))
	}

	if b.PlayerHP == 0 {
		b.Status = BattleLost
		b.appendLog(fmt.Sprintf("💀 **%s** đã gục ngã...", b.PlayerName))
	}
}

func (b *BattleState) appendLog(entry string) {
	b.Log = append(b.Log, entry)
	if len(b.Log) > maxBattleLogLines {
		b.Log = b.Log[len(b.Log)-maxBattleLogLines:]
	}
}
