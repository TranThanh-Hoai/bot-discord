package engine

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
)

// CombatPower returns a single comparable power rating for leaderboard sorting.
func CombatPower(p storage.Player, stats model.EffectiveStats) int {
	return stats.MaxHP/4 + stats.MaxMP/6 + stats.ATK*4 + stats.DEF*3 + int(math.Round(stats.CritRate*120)) + p.Level*10
}

// GuildBuff holds passive bonuses granted to all members of a guild.
type GuildBuff struct {
	ATKPct float64
	DEFPct float64
	EXPPct float64
}

// GuildBuffForLevel calculates passive guild bonuses based on guild level (1..10).
func GuildBuffForLevel(level int) GuildBuff {
	if level < 1 {
		return GuildBuff{}
	}
	if level > 10 {
		level = 10
	}
	pct := float64(level) * 0.02
	return GuildBuff{
		ATKPct: pct,
		DEFPct: pct,
		EXPPct: pct * 1.5,
	}
}

// ApplyGuildBuff applies passive ATK and DEF bonuses from a player's guild.
func ApplyGuildBuff(stats model.EffectiveStats, guildLevel int) model.EffectiveStats {
	buff := GuildBuffForLevel(guildLevel)
	if buff.ATKPct <= 0 {
		return stats
	}
	addATK := int(math.Round(float64(stats.ATK) * buff.ATKPct))
	addDEF := int(math.Round(float64(stats.DEF) * buff.DEFPct))
	stats.ATK += addATK
	stats.BonusATK += addATK
	stats.DEF += addDEF
	stats.BonusDEF += addDEF
	return stats
}

// ApplyGuildExpBuff applies the guild's passive EXP bonus to gained EXP.
// Returns (totalExp, bonusExp).
func ApplyGuildExpBuff(exp int64, guildLevel int) (total int64, bonus int64) {
	if exp <= 0 {
		return exp, 0
	}
	buff := GuildBuffForLevel(guildLevel)
	if buff.EXPPct <= 0 {
		return exp, 0
	}
	bonus = int64(math.Round(float64(exp) * buff.EXPPct))
	if bonus < 1 {
		bonus = 1
	}
	return exp + bonus, bonus
}

// --- PvP Duel ---

type DuelStatus string

const (
	DuelPending  DuelStatus = "pending"
	DuelActive   DuelStatus = "active"
	DuelFinished DuelStatus = "finished"
	DuelDeclined DuelStatus = "declined"
)

// DuelFighter captures one combatant inside a PvP duel.
type DuelFighter struct {
	UserID         string
	Name           string
	Class          model.ClassID
	Subclass       model.SubclassID
	Level          int
	HP             int
	MaxHP          int
	MP             int
	MaxMP          int
	ATK            int
	DEF            int
	CritRate       float64
	DamageType     model.DamageType
	Shield         int
	Effects        []model.ActiveEffect
	SkillCooldowns map[string]int
}

// UnlockedSkills returns all skills currently usable by the fighter (base + chosen subclass).
func (f *DuelFighter) UnlockedSkills() []model.ClassSkill {
	return model.UnlockedSkillsWithSubclass(f.Class, f.Subclass, f.Level)
}

// DuelState manages a turn-based PvP duel between two players.
type DuelState struct {
	ID         string
	Challenger *DuelFighter
	Opponent   *DuelFighter
	TurnUserID string
	Status     DuelStatus
	WinnerID   string
	LoserID    string
	Forfeited  bool
	Turn       int
	Log        []string
	CreatedAt  time.Time
	mu         sync.Mutex
}

// NewDuelState initializes a pending duel challenge.
func NewDuelState(p1 *storage.Player, s1 model.EffectiveStats, p2 *storage.Player, s2 model.EffectiveStats) *DuelState {
	return &DuelState{
		ID:         randomHexID(6),
		Challenger: newDuelFighter(p1, s1),
		Opponent:   newDuelFighter(p2, s2),
		TurnUserID: p1.UserID,
		Status:     DuelPending,
		Turn:       1,
		Log:        []string{fmt.Sprintf("⚔️ **%s** thách đấu **%s**!", p1.Name, p2.Name)},
		CreatedAt:  time.Now().UTC(),
	}
}

func newDuelFighter(p *storage.Player, stats model.EffectiveStats) *DuelFighter {
	classDef, ok := model.GetClass(model.ClassID(p.Class))
	if !ok {
		classDef, _ = model.GetClass(model.ClassWarrior)
	}
	return &DuelFighter{
		UserID:         p.UserID,
		Name:           p.Name,
		Class:          classDef.ID,
		Subclass:       model.SubclassID(p.Subclass),
		Level:          p.Level,
		HP:             stats.MaxHP,
		MaxHP:          stats.MaxHP,
		MP:             stats.MaxMP,
		MaxMP:          stats.MaxMP,
		ATK:            stats.ATK,
		DEF:            stats.DEF,
		CritRate:       stats.CritRate,
		DamageType:     classDef.DamageType,
		SkillCooldowns: make(map[string]int),
	}
}

// Accept starts a pending duel.
func (d *DuelState) Accept() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Status != DuelPending {
		return
	}
	d.Status = DuelActive
	d.appendLog(fmt.Sprintf("🔥 **%s** đã chấp nhận lời thách đấu! Lượt của **%s**.", d.Opponent.Name, d.Challenger.Name))
}

// Decline declines a pending duel.
func (d *DuelState) Decline() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Status != DuelPending {
		return
	}
	d.Status = DuelDeclined
	d.appendLog(fmt.Sprintf("❌ **%s** đã từ chối lời thách đấu.", d.Opponent.Name))
}

// ExecuteTurn processes one PvP action ("attack", "skill", "useskill", "forfeit") under lock.
func (d *DuelState) ExecuteTurn(actorID, action, skillID string, rng RNG) (finished bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.Status != DuelActive {
		return false, ErrBattleFinished
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	attacker, defender := d.Challenger, d.Opponent
	if actorID == d.Opponent.UserID {
		attacker, defender = d.Opponent, d.Challenger
	} else if actorID != d.Challenger.UserID {
		return false, errors.New("bạn không thuộc trận đấu này")
	}

	if action == "forfeit" {
		d.Status = DuelFinished
		d.Forfeited = true
		d.WinnerID = defender.UserID
		d.LoserID = attacker.UserID
		d.appendLog(fmt.Sprintf("🏳️ **%s** đã đầu hàng! **%s** chiến thắng!", attacker.Name, defender.Name))
		return true, nil
	}

	if d.TurnUserID != actorID {
		return false, errors.New("chưa đến lượt của bạn")
	}

	switch action {
	case "attack":
		dmg, crit := CalculateDamage(attacker.ATK, defender.DEF, 1.0, attacker.DamageType, 0, attacker.CritRate, rng)
		absorbed := absorbDuelShield(defender, &dmg)
		defender.HP = max(0, defender.HP-dmg)
		msg := fmt.Sprintf("⚔️ **%s** đánh **%s** gây **%d** sát thương.", attacker.Name, defender.Name, dmg)
		if crit {
			msg = fmt.Sprintf("💥 **%s** đánh CHÍ MẠNG **%s** gây **%d** sát thương!", attacker.Name, defender.Name, dmg)
		}
		if absorbed > 0 {
			msg += fmt.Sprintf(" (🛡️ chặn %d)", absorbed)
		}
		d.appendLog(msg)
	case "skill", "useskill":
		if skillID == "" {
			classDef, _ := model.GetClass(attacker.Class)
			skillID = classDef.StarterSkill.ID
		}
		sk, ok := model.GetSkillForBuild(attacker.Class, attacker.Subclass, skillID)
		if !ok || attacker.Level < sk.UnlockLevel {
			return false, ErrSkillLocked
		}
		if attacker.SkillCooldowns[sk.ID] > 0 {
			return false, ErrSkillOnCooldown
		}
		if attacker.MP < sk.MPCost {
			return false, ErrInsufficientMP
		}
		attacker.MP -= sk.MPCost
		if sk.Cooldown > 0 {
			attacker.SkillCooldowns[sk.ID] = sk.Cooldown + 1
		}
		critRate := min(MaxTotalCritRate, attacker.CritRate+sk.BonusCritRate)
		dmg, crit := CalculateDamage(attacker.ATK, defender.DEF, sk.Multiplier, sk.DamageType, sk.IgnoreDefRatio, critRate, rng)
		absorbed := absorbDuelShield(defender, &dmg)
		defender.HP = max(0, defender.HP-dmg)

		msg := fmt.Sprintf("✨ **%s** dùng **%s** gây **%d** sát thương!", attacker.Name, sk.Name, dmg)
		if crit {
			msg = fmt.Sprintf("✨💥 **%s** dùng **%s** CHÍ MẠNG gây **%d** sát thương!", attacker.Name, sk.Name, dmg)
		}
		if absorbed > 0 {
			msg += fmt.Sprintf(" (🛡️ chặn %d)", absorbed)
		}
		if sk.LifestealRatio > 0 {
			heal := max(1, int(math.Round(float64(dmg)*sk.LifestealRatio)))
			attacker.HP = min(attacker.MaxHP, attacker.HP+heal)
			msg += fmt.Sprintf(" • 🩸 +%d HP", heal)
		}
		d.appendLog(msg)

		if sk.Effect == model.EffectShield || sk.ID == "shield_bash" {
			shield := max(1, int(math.Round(float64(attacker.MaxHP)*sk.EffectPower)))
			attacker.Shield += shield
			d.appendLog(fmt.Sprintf("🛡️ **%s** nhận Khiên +%d!", attacker.Name, shield))
		}
		if sk.Effect != model.EffectNone && sk.Effect != model.EffectShield && sk.EffectChance > 0 && rng.Float64() < sk.EffectChance {
			dot := 0
			if sk.Effect == model.EffectPoison || sk.Effect == model.EffectBurn {
				dot = max(3, int(math.Round(float64(attacker.ATK)*sk.EffectPower)))
			}
			defender.Effects = upsertEffect(defender.Effects, model.ActiveEffect{
				Type:   sk.Effect,
				Turns:  max(1, sk.EffectTurns),
				Damage: dot,
			})
			d.appendLog(fmt.Sprintf("%s **%s** bị **%s**!", model.StatusEffectEmoji(sk.Effect), defender.Name, model.StatusEffectLabel(sk.Effect)))
		}
	default:
		return false, fmt.Errorf("unknown duel action %q", action)
	}

	if defender.HP == 0 {
		d.Status = DuelFinished
		d.WinnerID = attacker.UserID
		d.LoserID = defender.UserID
		d.appendLog(fmt.Sprintf("🏆 **%s** đã đánh bại **%s**!", attacker.Name, defender.Name))
		return true, nil
	}

	// Decrement attacker cooldowns
	for k, v := range attacker.SkillCooldowns {
		if v <= 1 {
			delete(attacker.SkillCooldowns, k)
		} else {
			attacker.SkillCooldowns[k] = v - 1
		}
	}

	// Tick DoT on defender before their turn
	stunned := tickFighterEffects(defender, d)
	if defender.HP == 0 {
		d.Status = DuelFinished
		d.WinnerID = attacker.UserID
		d.LoserID = defender.UserID
		d.appendLog(fmt.Sprintf("🏆 **%s** chiến thắng do hiệu ứng trạng thái!", attacker.Name))
		return true, nil
	}

	if stunned {
		d.appendLog(fmt.Sprintf("💫 **%s** bị Choáng và mất lượt!", defender.Name))
	} else {
		d.TurnUserID = defender.UserID
	}
	d.Turn++
	return false, nil
}

// DuelSnapshot is a lock-free copy of DuelState for UI rendering and persistence.
type DuelSnapshot struct {
	ID         string
	Challenger *DuelFighter
	Opponent   *DuelFighter
	TurnUserID string
	Status     DuelStatus
	WinnerID   string
	LoserID    string
	Forfeited  bool
	Turn       int
	Log        []string
	CreatedAt  time.Time
}

// Snapshot returns a safe copy of the duel state for rendering.
func (d *DuelState) Snapshot() DuelSnapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	c1 := *d.Challenger
	c2 := *d.Opponent
	c1.Effects = append([]model.ActiveEffect(nil), d.Challenger.Effects...)
	c2.Effects = append([]model.ActiveEffect(nil), d.Opponent.Effects...)
	c1.SkillCooldowns = make(map[string]int, len(d.Challenger.SkillCooldowns))
	for k, v := range d.Challenger.SkillCooldowns {
		c1.SkillCooldowns[k] = v
	}
	c2.SkillCooldowns = make(map[string]int, len(d.Opponent.SkillCooldowns))
	for k, v := range d.Opponent.SkillCooldowns {
		c2.SkillCooldowns[k] = v
	}
	return DuelSnapshot{
		ID:         d.ID,
		Challenger: &c1,
		Opponent:   &c2,
		TurnUserID: d.TurnUserID,
		Status:     d.Status,
		WinnerID:   d.WinnerID,
		LoserID:    d.LoserID,
		Forfeited:  d.Forfeited,
		Turn:       d.Turn,
		Log:        append([]string(nil), d.Log...),
		CreatedAt:  d.CreatedAt,
	}
}

// IsExpired reports whether the duel has exceeded ttl or is already finished/declined.
func (d *DuelState) IsExpired(now time.Time, ttl time.Duration) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Status == DuelFinished || d.Status == DuelDeclined {
		return true
	}
	return ttl > 0 && now.Sub(d.CreatedAt) > ttl
}

func absorbDuelShield(f *DuelFighter, dmg *int) int {
	if f.Shield <= 0 {
		return 0
	}
	abs := min(f.Shield, *dmg)
	f.Shield -= abs
	*dmg -= abs
	return abs
}

func tickFighterEffects(f *DuelFighter, d *DuelState) (stunned bool) {
	var rem []model.ActiveEffect
	for _, ef := range f.Effects {
		switch ef.Type {
		case model.EffectPoison, model.EffectBurn:
			f.HP = max(0, f.HP-ef.Damage)
			d.appendLog(fmt.Sprintf("%s **%s** chịu **%d** sát thương %s.", model.StatusEffectEmoji(ef.Type), f.Name, ef.Damage, model.StatusEffectLabel(ef.Type)))
		case model.EffectStun:
			stunned = true
		}
		ef.Turns--
		if ef.Turns > 0 {
			rem = append(rem, ef)
		}
	}
	f.Effects = rem
	return stunned
}

func (d *DuelState) appendLog(entry string) {
	d.Log = append(d.Log, entry)
	if len(d.Log) > 7 {
		d.Log = d.Log[len(d.Log)-7:]
	}
}

// --- World Boss / Guild Raid ---

// BossContribution records one player's damage contribution to a raid/world boss.
type BossContribution struct {
	UserID string
	Name   string
	Damage int
}

// BossSkillCooldown is the per-player cooldown for using the Skill button on a World Boss / Guild Raid.
const BossSkillCooldown = 18 * time.Second

// ErrBossSkillOnCooldown is returned when a player uses the Boss skill button before its cooldown ends.
var ErrBossSkillOnCooldown = errors.New("kỹ năng Boss đang hồi chiêu")

// WorldBossState tracks a live server-wide or guild-wide cooperative boss fight.
type WorldBossState struct {
	ID           string
	Name         string
	Emoji        string
	Level        int
	HP           int
	MaxHP        int
	DEF          int
	RewardGold   int64
	RewardExp    int64
	LastHitUser  string
	LastHitName  string
	Active       bool
	SpawnedAt    time.Time
	ExpiresAt    time.Time
	GuildID      int64 // 0 for global World Boss
	Log          []string
	Contrib      map[string]*BossContribution
	SkillReadyAt map[string]time.Time
	now          func() time.Time
	mu           sync.Mutex
}

// SetNow injects a custom clock function (useful for deterministic testing).
func (wb *WorldBossState) SetNow(fn func() time.Time) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.now = fn
}

func (wb *WorldBossState) nowUTC() time.Time {
	if wb.now != nil {
		return wb.now().UTC()
	}
	return time.Now().UTC()
}

var worldBossTemplates = []struct {
	Name       string
	Emoji      string
	Level      int
	MaxHP      int
	DEF        int
	RewardGold int64
	RewardExp  int64
}{
	{"Thần Hỏa Ignis", "🌋", 15, 2500, 14, 1500, 900},
	{"Băng Long Frostbite", "❄️", 18, 3200, 18, 2000, 1200},
	{"Hắc Vương Voidlord", "👁️", 22, 4200, 22, 2800, 1600},
}

// NewWorldBoss spawns a new global World Boss (or guild raid boss when guildID > 0).
func NewWorldBoss(guildID int64, guildLevel int, ttl time.Duration, rng RNG) *WorldBossState {
	if rng == nil {
		rng = DefaultRNG()
	}
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	tpl := worldBossTemplates[rng.Intn(len(worldBossTemplates))]
	maxHP := tpl.MaxHP
	rewardGold := tpl.RewardGold
	rewardExp := tpl.RewardExp
	if guildID > 0 {
		scale := 0.45 + float64(guildLevel)*0.12
		maxHP = int(math.Round(float64(maxHP) * scale))
		rewardGold = int64(math.Round(float64(rewardGold) * 0.40))
		rewardExp = int64(math.Round(float64(rewardExp) * 0.50))
	}
	now := time.Now().UTC()
	return &WorldBossState{
		ID:         randomHexID(6),
		Name:       tpl.Name,
		Emoji:      tpl.Emoji,
		Level:      tpl.Level,
		HP:         maxHP,
		MaxHP:      maxHP,
		DEF:        tpl.DEF,
		RewardGold: rewardGold,
		RewardExp:  rewardExp,
		Active:     true,
		SpawnedAt:    now,
		ExpiresAt:    now.Add(ttl),
		GuildID:      guildID,
		Log:          []string{fmt.Sprintf("%s **%s (Lv.%d)** đã giáng lâm!", tpl.Emoji, tpl.Name, tpl.Level)},
		Contrib:      make(map[string]*BossContribution),
		SkillReadyAt: make(map[string]time.Time),
	}
}

// BossHitResult describes the outcome of one player attack against the boss.
type BossHitResult struct {
	Damage   int
	IsCrit   bool
	Defeated bool
	Expired  bool
}

// Attack applies a player attack (or skill) to the boss thread-safely.
func (wb *WorldBossState) Attack(p *storage.Player, stats model.EffectiveStats, useSkill bool, rng RNG) (BossHitResult, error) {
	wb.mu.Lock()
	defer wb.mu.Unlock()

	if !wb.Active {
		return BossHitResult{}, errors.New("boss đã kết thúc")
	}
	now := wb.nowUTC()
	if now.After(wb.ExpiresAt) {
		wb.Active = false
		return BossHitResult{Expired: true}, errors.New("boss đã biến mất")
	}
	if rng == nil {
		rng = DefaultRNG()
	}

	classDef, _ := model.GetClass(model.ClassID(p.Class))
	mult := 1.0
	critRate := stats.CritRate
	ignoreDef := 0.0
	dmgType := classDef.DamageType
	skillTag := ""
	if useSkill {
		if wb.SkillReadyAt == nil {
			wb.SkillReadyAt = make(map[string]time.Time)
		}
		if readyAt, ok := wb.SkillReadyAt[p.UserID]; ok && now.Before(readyAt) {
			rem := readyAt.Sub(now).Round(time.Second)
			if rem < time.Second {
				rem = time.Second
			}
			return BossHitResult{}, fmt.Errorf("%w (còn %s — hãy dùng Tấn công)", ErrBossSkillOnCooldown, rem)
		}
		sk := classDef.StarterSkill
		if p.Subclass != "" {
			if sc, ok := model.GetSubclass(model.SubclassID(p.Subclass)); ok && sc.BaseClass == classDef.ID {
				sk = sc.Skill
			}
		}
		mult = sk.Multiplier
		critRate = min(MaxTotalCritRate, critRate+sk.BonusCritRate)
		ignoreDef = sk.IgnoreDefRatio
		dmgType = sk.DamageType
		skillTag = " [" + sk.Name + "]"
		wb.SkillReadyAt[p.UserID] = now.Add(BossSkillCooldown)
	}

	dmg, crit := CalculateDamage(stats.ATK, wb.DEF, mult, dmgType, ignoreDef, critRate, rng)
	wb.HP = max(0, wb.HP-dmg)

	entry, ok := wb.Contrib[p.UserID]
	if !ok {
		entry = &BossContribution{UserID: p.UserID, Name: p.Name}
		wb.Contrib[p.UserID] = entry
	}
	entry.Damage += dmg
	wb.LastHitUser = p.UserID
	wb.LastHitName = p.Name

	logLine := fmt.Sprintf("⚔️ **%s**%s gây **%d** dmg.", p.Name, skillTag, dmg)
	if crit {
		logLine = fmt.Sprintf("💥 **%s**%s CHÍ MẠNG gây **%d** dmg!", p.Name, skillTag, dmg)
	}
	wb.Log = append(wb.Log, logLine)
	if len(wb.Log) > 6 {
		wb.Log = wb.Log[len(wb.Log)-6:]
	}

	defeated := wb.HP == 0
	if defeated {
		wb.Active = false
		wb.Log = append(wb.Log, fmt.Sprintf("🏆 **%s** tung đòn kết liễu **%s**!", p.Name, wb.Name))
	}
	return BossHitResult{Damage: dmg, IsCrit: crit, Defeated: defeated}, nil
}

// TopContributors returns contributors sorted descending by damage dealt.
func (wb *WorldBossState) TopContributors() []BossContribution {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	out := make([]BossContribution, 0, len(wb.Contrib))
	for _, c := range wb.Contrib {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Damage > out[j].Damage
	})
	return out
}

// WorldBossSnapshot is a lock-free copy of WorldBossState for rendering.
type WorldBossSnapshot struct {
	ID          string
	Name        string
	Emoji       string
	Level       int
	HP          int
	MaxHP       int
	DEF         int
	RewardGold  int64
	RewardExp   int64
	LastHitUser string
	LastHitName string
	Active      bool
	SpawnedAt   time.Time
	ExpiresAt   time.Time
	GuildID     int64
	Log         []string
	Contrib     map[string]*BossContribution
}

// Snapshot returns a copy of the boss state for UI rendering.
func (wb *WorldBossState) Snapshot() WorldBossSnapshot {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	cp := WorldBossSnapshot{
		ID:          wb.ID,
		Name:        wb.Name,
		Emoji:       wb.Emoji,
		Level:       wb.Level,
		HP:          wb.HP,
		MaxHP:       wb.MaxHP,
		DEF:         wb.DEF,
		RewardGold:  wb.RewardGold,
		RewardExp:   wb.RewardExp,
		LastHitUser: wb.LastHitUser,
		LastHitName: wb.LastHitName,
		Active:      wb.Active,
		SpawnedAt:   wb.SpawnedAt,
		ExpiresAt:   wb.ExpiresAt,
		GuildID:     wb.GuildID,
		Log:         append([]string(nil), wb.Log...),
		Contrib:     make(map[string]*BossContribution, len(wb.Contrib)),
	}
	for k, v := range wb.Contrib {
		vc := *v
		cp.Contrib[k] = &vc
	}
	return cp
}

// --- Safe 2-Way Trade ---

// TradeState tracks a two-party trade offer with dual confirmation (anti-scam).
type TradeState struct {
	ID        string
	UserA     string
	NameA     string
	UserB     string
	NameB     string
	GoldA     int64
	GoldB     int64
	ItemsA    []int64
	ItemsB    []int64
	ConfirmA  bool
	ConfirmB  bool
	Executing bool
	Done      bool
	ChannelID string
	MessageID string
	CreatedAt time.Time
	mu        sync.Mutex
}

// NewTradeState creates a fresh trade session between A and B.
func NewTradeState(userA, nameA, userB, nameB string) *TradeState {
	return &TradeState{
		ID:        randomHexID(6),
		UserA:     userA,
		NameA:     nameA,
		UserB:     userB,
		NameB:     nameB,
		CreatedAt: time.Now().UTC(),
	}
}

// SetMessage records the Discord channel and message ID of the canonical trade embed.
func (t *TradeState) SetMessage(channelID, messageID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ChannelID = channelID
	t.MessageID = messageID
}

// GetMessage returns the recorded channel and message ID of the canonical trade embed.
func (t *TradeState) GetMessage() (channelID, messageID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ChannelID, t.MessageID
}

// MarkDone thread-safely marks the trade as completed.
func (t *TradeState) MarkDone() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Executing = false
	t.Done = true
}

// AbortExecution releases the execution lock and resets both confirmations after a failed DB swap.
func (t *TradeState) AbortExecution() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Executing = false
	t.ConfirmA = false
	t.ConfirmB = false
}

// Cancel thread-safely cancels the trade unless it is already executing or finished.
func (t *TradeState) Cancel() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Done {
		return errors.New("giao dịch đã kết thúc")
	}
	if t.Executing {
		return errors.New("giao dịch đang được thực thi, không thể hủy ngay lúc này")
	}
	t.Done = true
	return nil
}

// IsExpired reports whether the trade is completed or older than ttl.
func (t *TradeState) IsExpired(now time.Time, ttl time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Done {
		return true
	}
	if t.Executing {
		return false
	}
	return ttl > 0 && now.Sub(t.CreatedAt) > ttl
}

// SetGold updates a participant's gold offer and resets both confirmations.
func (t *TradeState) SetGold(userID string, amount int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Done || t.Executing {
		return errors.New("giao dịch đã kết thúc hoặc đang được xử lý")
	}
	if amount < 0 {
		return errors.New("số vàng không hợp lệ")
	}
	switch userID {
	case t.UserA:
		t.GoldA = amount
	case t.UserB:
		t.GoldB = amount
	default:
		return errors.New("bạn không thuộc giao dịch này")
	}
	t.ConfirmA = false
	t.ConfirmB = false
	return nil
}

// ToggleItem adds or removes an inventory row ID from a participant's offer and resets confirmations.
func (t *TradeState) ToggleItem(userID string, invID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Done || t.Executing {
		return errors.New("giao dịch đã kết thúc hoặc đang được xử lý")
	}
	var list *[]int64
	switch userID {
	case t.UserA:
		list = &t.ItemsA
	case t.UserB:
		list = &t.ItemsB
	default:
		return errors.New("bạn không thuộc giao dịch này")
	}
	for idx, existing := range *list {
		if existing == invID {
			*list = append((*list)[:idx], (*list)[idx+1:]...)
			t.ConfirmA = false
			t.ConfirmB = false
			return nil
		}
	}
	*list = append(*list, invID)
	t.ConfirmA = false
	t.ConfirmB = false
	return nil
}

// Confirm marks a participant as confirmed; returns true if both parties have now confirmed
// and atomically claims the execution lock so concurrent confirms cannot execute twice.
func (t *TradeState) Confirm(userID string) (bothConfirmed bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Done {
		return false, errors.New("giao dịch đã kết thúc")
	}
	if t.Executing {
		return false, errors.New("giao dịch đang được xử lý")
	}
	switch userID {
	case t.UserA:
		t.ConfirmA = true
	case t.UserB:
		t.ConfirmB = true
	default:
		return false, errors.New("bạn không thuộc giao dịch này")
	}
	if t.ConfirmA && t.ConfirmB {
		t.Executing = true
		return true, nil
	}
	return false, nil
}

// TradeSnapshot is a lock-free copy of TradeState for UI rendering and DB execution.
type TradeSnapshot struct {
	ID       string
	UserA    string
	NameA    string
	UserB    string
	NameB    string
	GoldA    int64
	GoldB    int64
	ItemsA   []int64
	ItemsB   []int64
	ConfirmA bool
	ConfirmB bool
	Done     bool
}

// Snapshot returns a safe copy of TradeState.
func (t *TradeState) Snapshot() TradeSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TradeSnapshot{
		ID:       t.ID,
		UserA:    t.UserA,
		NameA:    t.NameA,
		UserB:    t.UserB,
		NameB:    t.NameB,
		GoldA:    t.GoldA,
		GoldB:    t.GoldB,
		ItemsA:   append([]int64(nil), t.ItemsA...),
		ItemsB:   append([]int64(nil), t.ItemsB...),
		ConfirmA: t.ConfirmA,
		ConfirmB: t.ConfirmB,
		Done:     t.Done,
	}
}

func randomHexID(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
