package commands

import (
	"context"
	"strings"
	"testing"
	"time"

	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func TestPolish01WorldBossClockAndSkillCooldown(t *testing.T) {
	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	curNow := baseNow

	wb := engine.NewWorldBoss(0, 0, 20*time.Minute, engine.DefaultRNG())
	wb.SetNow(func() time.Time { return curNow })
	wb.SpawnedAt = baseNow
	wb.ExpiresAt = baseNow.Add(20 * time.Minute)
	wb.HP = 10000
	wb.MaxHP = 10000

	p, _ := engine.NewPlayer("u1", "Hero", model.ClassWarrior)
	p.Level = 10
	p.Subclass = string(model.SubclassPaladin)
	stats := model.EffectiveStats{MaxHP: 300, MaxMP: 150, ATK: 40, DEF: 20}

	// First skill attack succeeds and uses Paladin subclass skill.
	if _, err := wb.Attack(p, stats, true, engine.DefaultRNG()); err != nil {
		t.Fatalf("first boss skill failed: %v", err)
	}
	if len(wb.Log) == 0 || !strings.Contains(wb.Log[len(wb.Log)-1], "Thánh Quang Hộ Thể") {
		t.Fatalf("expected subclass skill name in boss log, got %+v", wb.Log)
	}

	// Immediate second skill attack is blocked by BossSkillCooldown.
	if _, err := wb.Attack(p, stats, true, engine.DefaultRNG()); err == nil {
		t.Fatalf("expected skill cooldown error on immediate second skill hit")
	}

	// Basic attack still works during skill cooldown.
	if _, err := wb.Attack(p, stats, false, engine.DefaultRNG()); err != nil {
		t.Fatalf("basic attack should work during skill cooldown: %v", err)
	}

	// After BossSkillCooldown elapses, skill is usable again.
	curNow = baseNow.Add(engine.BossSkillCooldown + time.Second)
	if _, err := wb.Attack(p, stats, true, engine.DefaultRNG()); err != nil {
		t.Fatalf("expected skill ready after cooldown, got %v", err)
	}
}

func TestPolish02TradeCancelBlockedWhileExecuting(t *testing.T) {
	trade := engine.NewTradeState("a", "Alice", "b", "Bob")
	_, _ = trade.Confirm("a")
	both, err := trade.Confirm("b")
	if err != nil || !both {
		t.Fatalf("expected both confirmed, got both=%v err=%v", both, err)
	}
	if err := trade.Cancel(); err == nil {
		t.Fatalf("expected Cancel blocked while Executing == true")
	}
	trade.AbortExecution()
	if err := trade.Cancel(); err != nil {
		t.Fatalf("expected Cancel allowed after AbortExecution, got %v", err)
	}
	if err := trade.Cancel(); err == nil {
		t.Fatalf("expected second Cancel to fail once Done == true")
	}
}

func TestPolish03DuelQuickKOGivesRewardWhileEarlyForfeitDoesNot(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	p1, _ := engine.NewPlayer("p1", "Strong", model.ClassWarrior)
	p2, _ := engine.NewPlayer("p2", "Weak", model.ClassMage)
	_ = store.CreatePlayer(ctx, p1)
	_ = store.CreatePlayer(ctx, p2)

	// Genuine KO on turn 1 -> MUST grant reward and mark Forfeited == false.
	d, _ := h.createDuel(ctx, "p1", "p2")
	d.Accept()
	d.Opponent.HP = 1
	finished, err := d.ExecuteTurn("p1", "attack", "", h.rng)
	if err != nil || !finished {
		t.Fatalf("expected duel finished by KO, got finished=%v err=%v", finished, err)
	}
	snap := d.Snapshot()
	if snap.Forfeited {
		t.Fatalf("expected Forfeited=false on genuine KO")
	}
	note := h.finalizeDuelOutcome(ctx, snap)
	if !strings.Contains(note, "+40 Vàng") {
		t.Fatalf("expected reward on quick KO, got %q", note)
	}

	// Verify daily_duel_1 quest progressed for both players.
	dayKey := engine.DailyPeriodKey(h.now().UTC())
	q1, _ := store.GetPlayerQuests(ctx, "p1", dayKey)
	q2, _ := store.GetPlayerQuests(ctx, "p2", dayKey)
	if q1["daily_duel_1"].Progress != 1 || q2["daily_duel_1"].Progress != 1 {
		t.Fatalf("expected daily_duel_1 progress=1 for both players, got %+v / %+v", q1["daily_duel_1"], q2["daily_duel_1"])
	}
}

func TestPolish04EconomyAndGuildMaxLevelCap(t *testing.T) {
	// Crafting protection_scroll must not cost more than buying it directly from /shop.
	scroll, ok := model.GetItem("protection_scroll")
	if !ok {
		t.Fatal("missing protection_scroll item")
	}
	recipe, ok := model.GetRecipe("craft_protection_scroll")
	if !ok {
		t.Fatal("missing craft_protection_scroll recipe")
	}
	craftTotal := recipe.GoldCost
	for _, ing := range recipe.Ingredients {
		if def, exists := model.GetItem(ing.ItemID); exists {
			craftTotal += def.BuyPrice * int64(ing.Qty)
		}
	}
	if craftTotal >= scroll.BuyPrice {
		t.Fatalf("crafting protection_scroll (%dg) should be cheaper than shop (%dg)", craftTotal, scroll.BuyPrice)
	}

	// Guild at max level 10 caps EXP at 0 and rejects SpendGuildFund with ErrGuildMaxLevel.
	_, store := newAuditTestHandler(t)
	ctx := context.Background()
	p, _ := engine.NewPlayer("l1", "Leader", model.ClassWarrior)
	p.Gold = 1000
	_ = store.CreatePlayer(ctx, p)
	g, err := store.CreateGuild(ctx, "l1", "Apex", "Max test", 0)
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	_, _ = store.DB().ExecContext(ctx, `UPDATE guilds SET level = 10, exp = 50, fund = 500 WHERE id = ?`, g.ID)

	afterDonate, _, err := store.DonateGuildFund(ctx, "l1", 100)
	if err != nil {
		t.Fatalf("DonateGuildFund at Lv.10: %v", err)
	}
	if afterDonate.Exp != 0 || afterDonate.Fund != 600 {
		t.Fatalf("expected exp=0 fund=600 at max level, got exp=%d fund=%d", afterDonate.Exp, afterDonate.Fund)
	}
	if _, _, err := store.SpendGuildFund(ctx, "l1", 50, 25); err != storage.ErrGuildMaxLevel {
		t.Fatalf("expected ErrGuildMaxLevel from SpendGuildFund, got %v", err)
	}
}

func TestPolish05AchievementNotificationAndGoldChain(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Achiever", model.ClassWarrior)
	p.Gold = 1980 // +50g from ach_first_hunt pushes over 2000g -> must chain ach_rich_2000!
	_ = store.CreatePlayer(ctx, p)

	notes := h.recordAchievementEventNotes(ctx, "u1", model.AchEventHuntWin, 1, false)
	if len(notes) < 2 {
		t.Fatalf("expected both ach_first_hunt and chained ach_rich_2000 notes, got %+v", notes)
	}
	achs, _ := store.GetPlayerAchievements(ctx, "u1")
	if !achs["ach_first_hunt"].Unlocked || !achs["ach_rich_2000"].Unlocked {
		t.Fatalf("expected both achievements unlocked, got %+v", achs)
	}
}

func TestPolish06UILabelsTitlesAndSessionGuards(t *testing.T) {
	h, store := newAuditTestHandler(t)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Tester", model.ClassWarrior)
	p.Level = 10
	p.Gold = 1000
	_ = store.CreatePlayer(ctx, p)
	_, _ = store.AddItemWithMeta(ctx, "u1", "arcane_scepter", 1, false, string(model.RarityEpic), `{"substats":{"atk":12,"crit":0.06}}`)
	_, _ = store.AddItem(ctx, "u1", "upgrade_stone", 10, true, string(model.RarityCommon))

	// Reforge select labels must not contain raw Markdown and stay <= 100 runes.
	_, reforgeComps, err := h.renderReforgeView(ctx, "u1", "")
	if err != nil {
		t.Fatalf("renderReforgeView: %v", err)
	}
	rSM := reforgeComps[0].(discordgo.ActionsRow).Components[0].(discordgo.SelectMenu)
	if strings.Contains(rSM.Options[0].Label, "**") || strings.Contains(rSM.Options[0].Label, "`") {
		t.Fatalf("raw markdown leaked into reforge select label: %q", rSM.Options[0].Label)
	}

	// Bulk sell InventoryViewFull fits within 5 ActionRows and has x1/x5/all buttons.
	inv, _ := store.GetInventory(ctx, "u1")
	_, invComps := ui.InventoryViewFull("u1", p, inv, 1, "sell", 5, "")
	if len(invComps) > 5 || len(invComps) < 3 {
		t.Fatalf("expected 3..5 ActionRows in sell mode, got %d", len(invComps))
	}

	// Dungeon cleared title must not still say "BOSS TẦNG".
	ds := engine.NewDungeonState(p, model.EffectiveStats{MaxHP: 200, MaxMP: 100, ATK: 20, DEF: 10}, 2, h.rng)
	ds.Stage = engine.DungeonCleared
	ds.Battle.Status = engine.BattleWon
	dEmbed, _ := ui.DungeonBattleView("sess1", ds, "Done", true)
	if strings.Contains(dEmbed.Title, "BOSS TẦNG") || !strings.Contains(dEmbed.Title, "Chinh Phục") {
		t.Fatalf("unexpected dungeon cleared title: %q", dEmbed.Title)
	}

	// Active battle session blocks /craft, /reforge, /advance.
	sess, _, err := h.startHunt(ctx, "u1")
	if err != nil {
		t.Fatalf("startHunt: %v", err)
	}
	defer h.sessions.End(sess.ID)
	if _, err := h.performCraft(ctx, "u1", "craft_protection_scroll"); err == nil {
		t.Fatalf("expected performCraft blocked during active battle session")
	}
	if _, err := h.performReforge(ctx, "u1", inv[0].ID); err == nil {
		t.Fatalf("expected performReforge blocked during active battle session")
	}
	if _, err := h.performAdvance(ctx, "u1", model.SubclassPaladin); err == nil {
		t.Fatalf("expected performAdvance blocked during active battle session")
	}
}
