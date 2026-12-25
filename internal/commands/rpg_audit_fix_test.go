package commands

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func newAuditTestHandler(t *testing.T) (*RPGHandler, *storage.Store) {
	t.Helper()
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	return h, store
}

func TestAudit01BattleSnapshotDeepClone(t *testing.T) {
	p, _ := engine.NewPlayer("u1", "Cloner", model.ClassWarrior)
	b := engine.NewBattle(p, model.EffectiveStats{MaxHP: 120, MaxMP: 50, ATK: 20, DEF: 10}, engine.DefaultRNG())
	b.SkillCooldowns["shield_bash"] = 2
	b.MonsterEffects = []model.ActiveEffect{{Type: model.EffectPoison, Turns: 3, Damage: 5}}
	b.PlayerEffects = []model.ActiveEffect{{Type: model.EffectShield, Turns: 2}}
	b.Log = []string{"turn 1"}

	cp := cloneBattleState(b)

	// Mutate original after clone; clone must stay unchanged.
	b.SkillCooldowns["shield_bash"] = 99
	b.SkillCooldowns["titan_breaker"] = 4
	b.MonsterEffects[0].Turns = 99
	b.PlayerEffects[0].Turns = 99
	b.Log[0] = "mutated"

	if cp.SkillCooldowns["shield_bash"] != 2 || len(cp.SkillCooldowns) != 1 {
		t.Fatalf("SkillCooldowns leaked between original and clone: %+v", cp.SkillCooldowns)
	}
	if cp.MonsterEffects[0].Turns != 3 || cp.PlayerEffects[0].Turns != 2 || cp.Log[0] != "turn 1" {
		t.Fatalf("slice fields leaked between original and clone: %+v", cp)
	}
}

func TestAudit02SubclassSkillAuthorization(t *testing.T) {
	p, _ := engine.NewPlayer("u1", "Knight", model.ClassWarrior)
	p.Level = 10
	stats := model.EffectiveStats{MaxHP: 300, MaxMP: 150, ATK: 40, DEF: 20, CritRate: 0.1}

	// No subclass yet: both Warrior subclass skills must be rejected.
	battle := engine.NewBattle(p, stats, engine.DefaultRNG())
	if err := battle.PlayerUseSkillByID("aegis_light", engine.DefaultRNG()); err != engine.ErrSkillLocked {
		t.Fatalf("expected ErrSkillLocked for unadvanced aegis_light, got %v", err)
	}
	if err := battle.PlayerUseSkillByID("blood_frenzy", engine.DefaultRNG()); err != engine.ErrSkillLocked {
		t.Fatalf("expected ErrSkillLocked for unadvanced blood_frenzy, got %v", err)
	}

	// Advance to Paladin: aegis_light allowed, blood_frenzy STILL locked.
	p.Subclass = string(model.SubclassPaladin)
	battlePal := engine.NewBattle(p, stats, engine.DefaultRNG())
	if err := battlePal.PlayerUseSkillByID("blood_frenzy", engine.DefaultRNG()); err != engine.ErrSkillLocked {
		t.Fatalf("expected ErrSkillLocked for Berserker skill on Paladin, got %v", err)
	}
	if err := battlePal.PlayerUseSkillByID("aegis_light", engine.DefaultRNG()); err != nil {
		t.Fatalf("expected Paladin to cast aegis_light, got %v", err)
	}

	// Same enforcement inside PvP DuelState.
	opp, _ := engine.NewPlayer("u2", "Mage", model.ClassMage)
	opp.Level = 10
	opp.Subclass = string(model.SubclassArchmage)
	duel := engine.NewDuelState(p, stats, opp, stats)
	duel.Accept()
	if _, err := duel.ExecuteTurn("u1", "useskill", "blood_frenzy", engine.DefaultRNG()); err != engine.ErrSkillLocked {
		t.Fatalf("expected ErrSkillLocked in duel for wrong subclass skill, got %v", err)
	}
	if _, err := duel.ExecuteTurn("u1", "useskill", "aegis_light", engine.DefaultRNG()); err != nil {
		t.Fatalf("expected Paladin to cast aegis_light in duel, got %v", err)
	}
}

func TestAudit03MultiStackConsumeAndTradeMerge(t *testing.T) {
	_, store := newAuditTestHandler(t)
	ctx := context.Background()

	u1, _ := engine.NewPlayer("u1", "Crafter", model.ClassWarrior)
	u1.Gold = 500
	u2, _ := engine.NewPlayer("u2", "Trader", model.ClassMage)
	u2.Gold = 500
	_ = store.CreatePlayer(ctx, u1)
	_ = store.CreatePlayer(ctx, u2)

	// Fragment upgrade_stone into 2 separate rows (2 + 3 = 5 total).
	_, err := store.DB().ExecContext(ctx,
		`INSERT INTO inventory_items (user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json) VALUES ('u1', 'upgrade_stone', 2, 0, 0, 'common', '{}'), ('u1', 'upgrade_stone', 3, 0, 0, 'common', '{}')`,
	)
	if err != nil {
		t.Fatalf("seed fragmented stacks: %v", err)
	}

	// Craft protection_scroll (costs 3 stones): must succeed across 2+1 rows leaving 2 stones.
	if _, _, err := store.CraftItemTx(ctx, "u1", 60, map[string]int{"upgrade_stone": 3}, "protection_scroll", 1, true, "rare", "{}"); err != nil {
		t.Fatalf("CraftItemTx across fragmented stacks failed: %v", err)
	}
	left, _ := store.CountItemQuantity(ctx, "u1", "upgrade_stone")
	if left != 2 {
		t.Fatalf("expected 2 upgrade_stone remaining, got %d", left)
	}

	// Trade stackable potions from u1 to u2 who already owns hp_potion_small -> must merge into 1 row.
	pot1, _ := store.AddItem(ctx, "u1", "hp_potion_small", 3, true, "common")
	_, _ = store.AddItem(ctx, "u2", "hp_potion_small", 2, true, "common")
	if err := store.ExecuteTradeTx(ctx, "u1", "u2", 0, 0, []int64{pot1.ID}, nil); err != nil {
		t.Fatalf("ExecuteTradeTx: %v", err)
	}
	u2Inv, _ := store.GetInventory(ctx, "u2")
	if len(u2Inv) != 1 || u2Inv[0].ItemID != "hp_potion_small" || u2Inv[0].Quantity != 5 {
		t.Fatalf("expected u2 potions merged into single row of 5, got %+v", u2Inv)
	}
}

func TestAudit04TradeConcurrentConfirmAndAbort(t *testing.T) {
	trade := engine.NewTradeState("a", "Alice", "b", "Bob")
	// Pre-confirm Alice.
	if both, err := trade.Confirm("a"); err != nil || both {
		t.Fatalf("expected single confirm, got both=%v err=%v", both, err)
	}

	// Race 10 goroutines calling Confirm("b") simultaneously; exactly 1 must win execution lock.
	var winners int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if both, err := trade.Confirm("b"); err == nil && both {
				atomic.AddInt32(&winners, 1)
			}
		}()
	}
	wg.Wait()
	if winners != 1 {
		t.Fatalf("expected exactly 1 execution winner, got %d", winners)
	}

	// While Executing == true, offer edits & expiry eviction must be blocked.
	if err := trade.SetGold("a", 99); err == nil {
		t.Fatalf("expected SetGold error while trade is executing")
	}
	if err := trade.ToggleItem("b", 123); err == nil {
		t.Fatalf("expected ToggleItem error while trade is executing")
	}
	if trade.IsExpired(time.Now().Add(time.Hour), time.Minute) {
		t.Fatalf("executing trade must not be reported expired")
	}

	// AbortExecution resets lock & both confirmations.
	trade.AbortExecution()
	snap := trade.Snapshot()
	if snap.ConfirmA || snap.ConfirmB || snap.Done {
		t.Fatalf("expected confirmations cleared after AbortExecution, got %+v", snap)
	}
	if err := trade.SetGold("a", 50); err != nil {
		t.Fatalf("expected SetGold allowed after AbortExecution, got %v", err)
	}
}

func TestAudit05DuelAntiFarmForfeitAndPairCooldown(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()
	baseNow := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return baseNow }

	p1, _ := engine.NewPlayer("p1", "Alice", model.ClassWarrior)
	p2, _ := engine.NewPlayer("p2", "Bob", model.ClassMage)
	_ = store.CreatePlayer(ctx, p1)
	_ = store.CreatePlayer(ctx, p2)

	// 1. Early forfeit on Turn 1 -> NO reward, NO win count, NO achievement.
	d1, _ := h.createDuel(ctx, "p1", "p2")
	d1.Accept()
	_, _ = d1.ExecuteTurn("p2", "forfeit", "", h.rng)
	note1 := h.finalizeDuelOutcome(ctx, d1.Snapshot())
	if !strings.Contains(note1, "không tính thưởng") {
		t.Fatalf("expected early forfeit anti-farm note, got %q", note1)
	}
	a1, _ := store.GetPlayer(ctx, "p1")
	if a1.DuelWins != 0 || a1.Gold != engine.StartingGold {
		t.Fatalf("expected no reward on early forfeit, got wins=%d gold=%d", a1.DuelWins, a1.Gold)
	}

	// 2. Legitimate victory after >= minDuelTurnsForReward turns -> rewards granted.
	d2, _ := h.createDuel(ctx, "p1", "p2")
	d2.Accept()
	_, _ = d2.ExecuteTurn("p1", "attack", "", h.rng)
	_, _ = d2.ExecuteTurn("p2", "attack", "", h.rng)
	_, _ = d2.ExecuteTurn("p2", "forfeit", "", h.rng)
	if d2.Snapshot().Turn < minDuelTurnsForReward {
		t.Fatalf("expected turn >= %d, got %d", minDuelTurnsForReward, d2.Snapshot().Turn)
	}
	note2 := h.finalizeDuelOutcome(ctx, d2.Snapshot())
	if !strings.Contains(note2, "+40 Vàng") {
		t.Fatalf("expected duel reward granted, got %q", note2)
	}
	a2, _ := store.GetPlayer(ctx, "p1")
	if a2.DuelWins != 1 || a2.Gold != engine.StartingGold+duelGoldReward {
		t.Fatalf("expected 1 win and +40 gold, got wins=%d gold=%d", a2.DuelWins, a2.Gold)
	}

	// 3. Immediate rematch hits persistent pair cooldown -> NO extra reward.
	d3 := engine.NewDuelState(p1, model.EffectiveStats{MaxHP: 100}, p2, model.EffectiveStats{MaxHP: 100})
	d3.Accept()
	d3.Turn = minDuelTurnsForReward
	d3.Status = engine.DuelFinished
	d3.WinnerID = "p1"
	d3.LoserID = "p2"
	note3 := h.finalizeDuelOutcome(ctx, d3.Snapshot())
	if !strings.Contains(note3, "giao hữu") {
		t.Fatalf("expected cooldown friendly-match note, got %q", note3)
	}
	a3, _ := store.GetPlayer(ctx, "p1")
	if a3.DuelWins != 1 {
		t.Fatalf("expected duel wins unchanged during cooldown, got %d", a3.DuelWins)
	}

	// 4. After cooldown elapses -> rematch grants reward again.
	h.now = func() time.Time { return baseNow.Add(duelPairRewardCooldown + time.Minute) }
	note4 := h.finalizeDuelOutcome(ctx, d3.Snapshot())
	if !strings.Contains(note4, "+40 Vàng") {
		t.Fatalf("expected reward after cooldown elapsed, got %q", note4)
	}
}

func TestAudit06And07GuildExpPetBuffLeaderboardTitle(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Hero", model.ClassWarrior)
	p.Gold = 1000
	p.Exp = engine.ExpToNextLevel(1) - 10 // guarantees level-up on battle win
	p.ActiveTitle = "Kẻ Diệt Thần"
	_ = store.CreatePlayer(ctx, p)

	g, err := store.CreateGuild(ctx, "u1", "Solaris", "Guild", guildCreateCost)
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	// Raise guild to Lv.5 -> +10% ATK/DEF, +15% EXP.
	_, _ = store.DB().ExecContext(ctx, `UPDATE guilds SET level = 5 WHERE id = ?`, g.ID)
	_, _, err = store.BuyPetTx(ctx, "u1", "mini_golem", "Golem", 450)
	if err != nil {
		t.Fatalf("BuyPetTx: %v", err)
	}

	loaded, statsFull, _, _ := h.loadProfile(ctx, "u1")
	battle := engine.NewBattle(loaded, statsFull, h.rng)
	battle.MonsterExpReward = 100
	battle.Status = engine.BattleWon
	note, err := h.grantBattleVictoryRewards(ctx, battle, 0)
	if err != nil {
		t.Fatalf("grantBattleVictoryRewards: %v", err)
	}
	if !strings.Contains(note, "Guild") {
		t.Fatalf("expected Guild EXP bonus shown in reward note, got: %q", note)
	}

	// Verify level-up refilled HP to FULL effective MaxHP including Pet + Guild.
	afterP, afterStats, _, _ := h.loadProfile(ctx, "u1")
	if afterP.Level < 2 || afterP.HP != afterStats.MaxHP {
		t.Fatalf("expected level-up refill to full effective MaxHP (%d), got Lv.%d HP=%d", afterStats.MaxHP, afterP.Level, afterP.HP)
	}

	// Unequipping/equipping cloth_tunic must NOT strip Pet/Guild MaxHP.
	tunic, _ := store.AddItem(ctx, "u1", "cloth_tunic", 1, false, "common")
	if _, err := h.useOrToggleInventoryItem(ctx, "u1", tunic.ID); err != nil {
		t.Fatalf("equip tunic: %v", err)
	}
	if _, err := h.useOrToggleInventoryItem(ctx, "u1", tunic.ID); err != nil {
		t.Fatalf("unequip tunic: %v", err)
	}
	afterUnequip, afterUnequipStats, _, _ := h.loadProfile(ctx, "u1")
	if afterUnequip.HP != afterUnequipStats.MaxHP {
		t.Fatalf("expected HP clamped to full effective MaxHP (%d) including pet/guild, got %d", afterUnequipStats.MaxHP, afterUnequip.HP)
	}

	// Leaderboard Power includes Pet/Guild buff and displays ActiveTitle.
	entries, err := h.buildLeaderboard(ctx, "power")
	if err != nil || len(entries) != 1 {
		t.Fatalf("buildLeaderboard: len=%d err=%v", len(entries), err)
	}
	expectedPower := engine.CombatPower(*afterUnequip, afterUnequipStats)
	if entries[0].Power != expectedPower {
		t.Fatalf("expected leaderboard power %d (with pet+guild), got %d", expectedPower, entries[0].Power)
	}
	if entries[0].ActiveTitle != "Kẻ Diệt Thần" {
		t.Fatalf("expected ActiveTitle on leaderboard entry, got %q", entries[0].ActiveTitle)
	}
	lbEmbed, _ := ui.LeaderboardView("power", entries)
	if !strings.Contains(lbEmbed.Description, "Kẻ Diệt Thần") {
		t.Fatalf("expected ActiveTitle rendered in LeaderboardView, got %q", lbEmbed.Description)
	}
}

func TestAudit08DuelAllSkillsAndSubclassMenu(t *testing.T) {
	p1, _ := engine.NewPlayer("u1", "Pal", model.ClassWarrior)
	p1.Level = 10
	p1.Subclass = string(model.SubclassPaladin)
	p2, _ := engine.NewPlayer("u2", "Arch", model.ClassMage)
	p2.Level = 10
	p2.Subclass = string(model.SubclassArchmage)
	stats := model.EffectiveStats{MaxHP: 300, MaxMP: 150, ATK: 40, DEF: 20}

	duel := engine.NewDuelState(p1, stats, p2, stats)
	duel.Accept()
	_, comps := ui.DuelActiveView(duel.Snapshot(), "", false)
	if len(comps) < 2 {
		t.Fatalf("expected skill select menu row + button row in DuelActiveView, got %d rows", len(comps))
	}
	row := comps[0].(discordgo.ActionsRow)
	sm := row.Components[0].(discordgo.SelectMenu)
	if !strings.HasPrefix(sm.CustomID, "rpg:duel:useskill:") || len(sm.Options) != 5 {
		t.Fatalf("expected 5 skills (4 base + 1 subclass) in duel select menu, got customID=%q len=%d", sm.CustomID, len(sm.Options))
	}
}

func TestAudit09StaminaPreservationAndDungeonFlee(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()
	baseNow := time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return baseNow }

	// Player has 50/100 stamina with 3 minutes elapsed toward next tick.
	threeMinAgo := baseNow.Add(-3 * time.Minute)
	p, _ := engine.NewPlayer("u1", "Delver", model.ClassWarrior)
	p.Stamina = 50
	p.StaminaUpdatedAt = &threeMinAgo
	_ = store.CreatePlayer(ctx, p)

	sess, ds, err := h.startDungeon(ctx, "u1")
	if err != nil {
		t.Fatalf("startDungeon: %v", err)
	}
	afterStart, _ := store.GetPlayer(ctx, "u1")
	if afterStart.Stamina != 50-dungeonStaminaCost {
		t.Fatalf("expected stamina %d, got %d", 50-dungeonStaminaCost, afterStart.Stamina)
	}
	if afterStart.StaminaUpdatedAt == nil || !afterStart.StaminaUpdatedAt.UTC().Equal(threeMinAgo) {
		t.Fatalf("startDungeon must preserve StaminaUpdatedAt (%v), got %v", threeMinAgo, afterStart.StaminaUpdatedAt)
	}

	// Damage player mid-dungeon and flee -> HP/MP must be persisted.
	ds.Battle.PlayerHP = 37
	ds.Battle.PlayerMP = 11
	if _, _, ended, err := h.processDungeonAction(ctx, "u1", sess.ID, "flee", ""); err != nil || !ended {
		t.Fatalf("flee dungeon failed: ended=%v err=%v", ended, err)
	}
	afterFlee, _ := store.GetPlayer(ctx, "u1")
	if afterFlee.HP != 37 || afterFlee.MP != 11 {
		t.Fatalf("expected dungeon flee HP/MP persisted (37/11), got %d/%d", afterFlee.HP, afterFlee.MP)
	}

	// claimDaily regenerates elapsed stamina first (advance +2m -> +1 regen tick on top of 35 -> 36 + daily 30 = 66).
	h.now = func() time.Time { return baseNow.Add(2 * time.Minute) }
	afterDaily, eval, err := h.claimDaily(ctx, "u1")
	if err != nil || !eval.Eligible {
		t.Fatalf("claimDaily failed: eval=%+v err=%v", eval, err)
	}
	if afterDaily.Stamina != 36+eval.Stamina {
		t.Fatalf("expected daily stamina %d (35+1 regen+%d daily), got %d", 36+eval.Stamina, eval.Stamina, afterDaily.Stamina)
	}
}

func TestAudit10AchievementsAndPetExpAllSources(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	seller, _ := engine.NewPlayer("s1", "RichSeller", model.ClassWarrior)
	seller.Gold = 1950
	buyer, _ := engine.NewPlayer("b1", "Buyer", model.ClassMage)
	buyer.Gold = 500
	_ = store.CreatePlayer(ctx, seller)
	_ = store.CreatePlayer(ctx, buyer)
	_, _, _ = store.BuyPetTx(ctx, "s1", "wolf_pup", "Sói", 0)

	// Selling on market pushes seller over 2000g -> unlocks ach_rich_2000.
	blade, _ := store.AddItem(ctx, "s1", "wooden_sword", 1, false, "common")
	ml, _ := store.ListMarketItemQtyTx(ctx, "s1", blade.ID, 1, 200, marketTTL)
	if _, err := h.buyMarketListing(ctx, "b1", ml.ID); err != nil {
		t.Fatalf("buyMarketListing: %v", err)
	}
	achs, _ := store.GetPlayerAchievements(ctx, "s1")
	if !achs["ach_rich_2000"].Unlocked {
		t.Fatalf("expected ach_rich_2000 unlocked for market seller")
	}

	// World Boss defeat grants Pet EXP & Guild EXP bonus note.
	g, _ := store.CreateGuild(ctx, "s1", "BossHunters", "Test", 0)
	_, _ = store.DB().ExecContext(ctx, `UPDATE guilds SET level = 5 WHERE id = ?`, g.ID)
	boss, _ := h.spawnGlobalWorldBoss()
	boss.HP = 1
	pLoaded, stats, _, _ := h.loadProfile(ctx, "s1")
	if _, err := boss.Attack(pLoaded, stats, true, h.rng); err != nil {
		t.Fatalf("boss.Attack: %v", err)
	}
	note := h.distributeBossRewards(ctx, boss)
	if !strings.Contains(note, "Guild") {
		t.Fatalf("expected Guild EXP bonus in world boss rewards: %q", note)
	}
	pet, _ := store.GetActivePet(ctx, "s1")
	if pet == nil || pet.Exp <= 0 {
		t.Fatalf("expected active pet to receive EXP from world boss, got %+v", pet)
	}
}

func TestAudit11ReforgeEmbedCapAndInventorySalvageUX(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Hoarder", model.ClassWarrior)
	_ = store.CreatePlayer(ctx, p)
	for i := 0; i < 35; i++ {
		_, _ = store.AddItemWithMeta(ctx, "u1", "flame_blade", 1, false, string(model.RarityEpic), `{"substats":{"atk":10,"crit":0.05}}`)
	}
	embed, comps, err := h.renderReforgeView(ctx, "u1", "")
	if err != nil {
		t.Fatalf("renderReforgeView: %v", err)
	}
	if len([]rune(embed.Description)) > 4096 {
		t.Fatalf("reforge embed description exceeded Discord 4096 limit: %d", len([]rune(embed.Description)))
	}
	if !strings.Contains(embed.Description, "và 15 trang bị khác") {
		t.Fatalf("expected truncation summary for 35 items, got: %s", embed.Description)
	}
	row := comps[0].(discordgo.ActionsRow)
	sm := row.Components[0].(discordgo.SelectMenu)
	if len(sm.Options) != 25 {
		t.Fatalf("expected 25 capped select options in reforge view, got %d", len(sm.Options))
	}

	// Inventory salvage mode hides potions & equipped gear from Select Menu options.
	items := []storage.InventoryItem{
		{ID: 1, ItemID: "hp_potion_small", Quantity: 3, Equipped: false, Rarity: "common"},
		{ID: 2, ItemID: "iron_blade", Quantity: 1, Equipped: true, Rarity: "uncommon"},
		{ID: 3, ItemID: "wooden_sword", Quantity: 1, Equipped: false, Rarity: "common"},
	}
	invEmbed, invComps := ui.InventoryViewWithMode("u1", p, items, 1, "salvage", "")
	if !strings.Contains(invEmbed.Description, "không thể phân giải") {
		t.Fatalf("expected clear non-salvageable label in description: %q", invEmbed.Description)
	}
	invRow := invComps[0].(discordgo.ActionsRow)
	invSM := invRow.Components[0].(discordgo.SelectMenu)
	if len(invSM.Options) != 1 || invSM.Options[0].Value != "3" {
		t.Fatalf("expected only unequipped wooden_sword (#3) in salvage select menu, got %+v", invSM.Options)
	}
}
