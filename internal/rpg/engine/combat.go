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
	maxBattleLogLines = 7
	fleeSuccessChance = 0.70
	critMultiplier    = 1.50
	magicalDefFactor  = 0.65
)

var (
	// ErrBattleFinished is returned when attempting an action on a completed battle.
	ErrBattleFinished = errors.New("battle is already finished")
	// ErrInsufficientMP is returned when the player lacks MP to cast their skill.
	ErrInsufficientMP = errors.New("not enough MP for skill")
	// ErrSkillOnCooldown is returned when attempting to cast a skill still on cooldown.
	ErrSkillOnCooldown = errors.New("skill is on cooldown")
	// ErrSkillLocked is returned when attempting to cast an unknown or locked skill.
	ErrSkillLocked = errors.New("skill is locked or unknown")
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
	PlayerUserID    string
	PlayerName      string
	PlayerClass     model.ClassID
	PlayerSubclass  model.SubclassID
	PlayerLevel     int
	PlayerHP        int
	PlayerMaxHP     int
	PlayerMP        int
	PlayerMaxMP     int
	PlayerATK       int
	PlayerDEF       int
	PlayerCrit      float64
	PlayerDmgTyp    model.DamageType
	PlayerShield    int
	PlayerLifesteal float64
	PlayerEffects   []model.ActiveEffect
	Skill           model.ClassSkill
	SkillCooldowns  map[string]int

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
	MonsterEffects    []model.ActiveEffect
	MonsterExpReward  int64
	MonsterGoldMin    int64
	MonsterGoldMax    int64
	MonsterDrops      []model.LootDrop

	FloorBonus int
	Turn       int
	Log        []string
	Status     BattleStatus
}

// DroppedItem represents an item looted upon winning a battle.
type DroppedItem struct {
	Item         model.ItemDef
	Quantity     int
	Rarity       model.Rarity
	MetadataJSON string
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
	return scaleMonster(pool[rng.Intn(len(pool))], playerLevel)
}

// SpawnMonsterByZone selects and scales a monster from a specific hunting zone.
// If zone is empty or invalid, falls back to SpawnMonster.
func SpawnMonsterByZone(playerLevel int, zone string, rng RNG) (model.MonsterDef, int) {
	if rng == nil {
		rng = DefaultRNG()
	}
	if zone == "" {
		return SpawnMonster(playerLevel, rng)
	}
	pool := model.MonstersByZone(zone)
	if len(pool) == 0 {
		return SpawnMonster(playerLevel, rng)
	}
	return scaleMonster(pool[rng.Intn(len(pool))], playerLevel)
}

func scaleMonster(m model.MonsterDef, playerLevel int) (model.MonsterDef, int) {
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
	m, mLevel := SpawnMonster(p.Level, rng)
	return NewBattleWithMonster(p, stats, m, mLevel)
}

// NewBattleInZone initializes a new turn-based encounter in a specific hunting zone.
func NewBattleInZone(p *storage.Player, stats model.EffectiveStats, zone string, rng RNG) *BattleState {
	if rng == nil {
		rng = DefaultRNG()
	}
	m, mLevel := SpawnMonsterByZone(p.Level, zone, rng)
	return NewBattleWithMonster(p, stats, m, mLevel)
}

// NewBattleWithMonster creates a BattleState against a specific monster template (used by /dungeon).
func NewBattleWithMonster(p *storage.Player, stats model.EffectiveStats, m model.MonsterDef, mLevel int) *BattleState {
	classDef, ok := model.GetClass(model.ClassID(p.Class))
	if !ok {
		classDef, _ = model.GetClass(model.ClassWarrior)
	}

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
		PlayerSubclass:    model.SubclassID(p.Subclass),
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
		SkillCooldowns:    make(map[string]int),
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

// UnlockedSkills returns the class skills currently unlocked by the player in this battle.
func (b *BattleState) UnlockedSkills() []model.ClassSkill {
	return model.UnlockedSkillsWithSubclass(b.PlayerClass, b.PlayerSubclass, b.PlayerLevel)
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

// PlayerAttack executes a basic attack turn followed by status ticks & monster counter-attack.
func (b *BattleState) PlayerAttack(rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	dmg, crit := CalculateDamage(b.PlayerATK, b.MonsterDEF, 1.0, b.PlayerDmgTyp, 0, b.PlayerCrit, rng)
	b.MonsterHP = max(0, b.MonsterHP-dmg)

	msg := fmt.Sprintf("⚔️ **%s** tấn công gây **%d** sát thương.", b.PlayerName, dmg)
	if crit {
		msg = fmt.Sprintf("💥 **%s** đánh chí mạng gây **%d** sát thương!", b.PlayerName, dmg)
	}
	if b.PlayerLifesteal > 0 {
		heal := b.applyLifesteal(dmg, b.PlayerLifesteal)
		if heal > 0 {
			msg += fmt.Sprintf(" (+%d HP hút máu)", heal)
		}
	}
	b.appendLog(msg)

	b.endPlayerTurn(rng)
	return nil
}

// PlayerSkill casts the player's primary starter skill if MP is sufficient.
func (b *BattleState) PlayerSkill(rng RNG) error {
	return b.PlayerUseSkillByID(b.Skill.ID, rng)
}

// PlayerUseSkillByID casts any unlocked class skill by ID, handling cooldowns, MP, and status effects.
func (b *BattleState) PlayerUseSkillByID(skillID string, rng RNG) error {
	if b.Status != BattleOngoing {
		return ErrBattleFinished
	}
	sk, ok := model.GetSkillForBuild(b.PlayerClass, b.PlayerSubclass, skillID)
	if !ok || b.PlayerLevel < sk.UnlockLevel {
		return ErrSkillLocked
	}
	if b.SkillCooldowns == nil {
		b.SkillCooldowns = make(map[string]int)
	}
	if b.SkillCooldowns[sk.ID] > 0 {
		return ErrSkillOnCooldown
	}
	if b.PlayerMP < sk.MPCost {
		return ErrInsufficientMP
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	b.PlayerMP -= sk.MPCost
	if sk.Cooldown > 0 {
		b.SkillCooldowns[sk.ID] = sk.Cooldown + 1 // decremented at end of this turn
	}

	critRate := min(MaxTotalCritRate, b.PlayerCrit+sk.BonusCritRate)
	dmg, crit := CalculateDamage(
		b.PlayerATK,
		b.MonsterDEF,
		sk.Multiplier,
		sk.DamageType,
		sk.IgnoreDefRatio,
		critRate,
		rng,
	)
	b.MonsterHP = max(0, b.MonsterHP-dmg)

	msg := fmt.Sprintf("✨ **%s** tung **%s** gây **%d** sát thương! (-%d MP)", b.PlayerName, sk.Name, dmg, sk.MPCost)
	if crit {
		msg = fmt.Sprintf("✨💥 **%s** tung **%s** CHÍ MẠNG gây **%d** sát thương! (-%d MP)", b.PlayerName, sk.Name, dmg, sk.MPCost)
	}

	// Lifesteal from skill or passive buff
	ls := sk.LifestealRatio + b.PlayerLifesteal
	if ls > 0 {
		heal := b.applyLifesteal(dmg, ls)
		if heal > 0 {
			msg += fmt.Sprintf(" • 🩸 +%d HP", heal)
		}
	}
	b.appendLog(msg)

	// Apply skill status effect
	b.applySkillEffect(sk, rng)

	b.endPlayerTurn(rng)
	return nil
}

// PlayerHeal consumes a healing item in combat, restores HP/MP, and advances the turn.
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

	b.endPlayerTurn(rng)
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
	b.endPlayerTurn(rng)
	return nil
}

// RollVictoryRewards rolls gold and item drops (with rarity & substats for gear) for a won battle.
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
			rarity := itemDef.Rarity
			metaJSON := "{}"
			if itemDef.IsEquipment() {
				rarity = RollDropRarity(itemDef.Rarity, b.FloorBonus, rng)
				subs := RollSubstats(rarity, rng)
				metaJSON = model.ItemMetadata{Substats: subs}.Marshal()
			}
			drops = append(drops, DroppedItem{
				Item:         itemDef,
				Quantity:     qty,
				Rarity:       rarity,
				MetadataJSON: metaJSON,
			})
		}
	}

	return VictoryReward{
		Exp:   b.MonsterExpReward,
		Gold:  gold,
		Drops: drops,
	}
}

func (b *BattleState) applyLifesteal(dmg int, ratio float64) int {
	if dmg <= 0 || ratio <= 0 {
		return 0
	}
	amount := max(1, int(math.Round(float64(dmg)*ratio)))
	before := b.PlayerHP
	b.PlayerHP = min(b.PlayerMaxHP, b.PlayerHP+amount)
	return b.PlayerHP - before
}

func (b *BattleState) applySkillEffect(sk model.ClassSkill, rng RNG) {
	if sk.Effect == model.EffectNone {
		return
	}

	// Shield bash grants both shield and chance to stun.
	if sk.ID == "shield_bash" && sk.EffectPower > 0 {
		shield := max(1, int(math.Round(float64(b.PlayerMaxHP)*sk.EffectPower)))
		b.PlayerShield += shield
		b.appendLog(fmt.Sprintf("🛡️ **%s** tạo khiên hấp thụ **%d** sát thương!", b.PlayerName, shield))
	}

	if sk.Effect == model.EffectShield {
		shield := max(1, int(math.Round(float64(b.PlayerMaxHP)*sk.EffectPower)))
		b.PlayerShield += shield
		b.appendLog(fmt.Sprintf("🛡️ **%s** kích hoạt **Khiên** (+%d hấp thụ)!", b.PlayerName, shield))
		return
	}

	if sk.EffectChance > 0 && rng.Float64() < sk.EffectChance {
		dot := 0
		if sk.Effect == model.EffectPoison || sk.Effect == model.EffectBurn {
			dot = max(3, int(math.Round(float64(b.PlayerATK)*sk.EffectPower)))
		}
		b.MonsterEffects = upsertEffect(b.MonsterEffects, model.ActiveEffect{
			Type:   sk.Effect,
			Turns:  max(1, sk.EffectTurns),
			Damage: dot,
		})
		b.appendLog(fmt.Sprintf("%s **%s** bị **%s** (%d lượt)!", model.StatusEffectEmoji(sk.Effect), b.MonsterName, model.StatusEffectLabel(sk.Effect), max(1, sk.EffectTurns)))
	}
}

func (b *BattleState) endPlayerTurn(rng RNG) {
	if b.MonsterHP == 0 {
		b.Status = BattleWon
		b.appendLog(fmt.Sprintf("🏆 %s **%s** đã bị hạ gục!", b.MonsterEmoji, b.MonsterName))
		return
	}

	// Tick DoT effects on monster (Poison / Burn).
	stunned := b.tickMonsterEffects()
	if b.MonsterHP == 0 {
		b.Status = BattleWon
		b.appendLog(fmt.Sprintf("🏆 %s **%s** đã bị hạ gục bởi hiệu ứng trạng thái!", b.MonsterEmoji, b.MonsterName))
		return
	}

	if stunned {
		b.appendLog(fmt.Sprintf("💫 %s **%s** bị Choáng và mất lượt!", b.MonsterEmoji, b.MonsterName))
	} else {
		b.monsterCounterAttack(rng)
	}

	// Decrement skill cooldowns.
	for id, cd := range b.SkillCooldowns {
		if cd <= 1 {
			delete(b.SkillCooldowns, id)
		} else {
			b.SkillCooldowns[id] = cd - 1
		}
	}
	b.Turn++
}

func (b *BattleState) tickMonsterEffects() (stunned bool) {
	var remaining []model.ActiveEffect
	for _, ef := range b.MonsterEffects {
		switch ef.Type {
		case model.EffectPoison, model.EffectBurn:
			b.MonsterHP = max(0, b.MonsterHP-ef.Damage)
			b.appendLog(fmt.Sprintf("%s %s chịu **%d** sát thương %s.", model.StatusEffectEmoji(ef.Type), b.MonsterName, ef.Damage, model.StatusEffectLabel(ef.Type)))
		case model.EffectStun:
			stunned = true
		}
		ef.Turns--
		if ef.Turns > 0 {
			remaining = append(remaining, ef)
		}
	}
	b.MonsterEffects = remaining
	return stunned
}

func (b *BattleState) monsterCounterAttack(rng RNG) {
	dmg, crit := CalculateDamage(b.MonsterATK, b.PlayerDEF, 1.0, b.MonsterDamageType, 0, b.MonsterCrit, rng)
	absorbed := 0
	if b.PlayerShield > 0 {
		absorbed = min(b.PlayerShield, dmg)
		b.PlayerShield -= absorbed
		dmg -= absorbed
	}
	b.PlayerHP = max(0, b.PlayerHP-dmg)

	msg := fmt.Sprintf("🐾 %s **%s** phản công gây **%d** sát thương.", b.MonsterEmoji, b.MonsterName, dmg)
	if crit {
		msg = fmt.Sprintf("💢 %s **%s** phản công CHÍ MẠNG gây **%d** sát thương!", b.MonsterEmoji, b.MonsterName, dmg)
	}
	if absorbed > 0 {
		msg += fmt.Sprintf(" (🛡️ Khiên chặn %d)", absorbed)
	}
	b.appendLog(msg)

	if b.PlayerHP == 0 {
		b.Status = BattleLost
		b.appendLog(fmt.Sprintf("💀 **%s** đã gục ngã...", b.PlayerName))
	}
}

func upsertEffect(effects []model.ActiveEffect, next model.ActiveEffect) []model.ActiveEffect {
	for i := range effects {
		if effects[i].Type == next.Type {
			if next.Turns > effects[i].Turns {
				effects[i].Turns = next.Turns
			}
			if next.Damage > effects[i].Damage {
				effects[i].Damage = next.Damage
			}
			return effects
		}
	}
	return append(effects, next)
}

func (b *BattleState) appendLog(entry string) {
	b.Log = append(b.Log, entry)
	if len(b.Log) > maxBattleLogLines {
		b.Log = b.Log[len(b.Log)-maxBattleLogLines:]
	}
}
