package commands

import (
	"context"
	"testing"

	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
)

func TestPhase4DuelWorldBossTradeLeaderboardGuild(t *testing.T) {
	h, store := newTestRPGHandler(t)
	ctx := context.Background()

	// Seed 2 players
	if _, _, err := h.createCharacter(ctx, "u1", "Alice", model.ClassWarrior); err != nil {
		t.Fatalf("create Alice failed: %v", err)
	}
	if _, _, err := h.createCharacter(ctx, "u2", "Bob", model.ClassMage); err != nil {
		t.Fatalf("create Bob failed: %v", err)
	}
	p1, _ := store.GetPlayer(ctx, "u1")
	p1.Gold = 500
	p1.Level = 4
	p1.TowerFloor = 3
	_ = store.UpdatePlayer(ctx, p1)
	p2, _ := store.GetPlayer(ctx, "u2")
	p2.Gold = 300
	p2.Level = 2
	_ = store.UpdatePlayer(ctx, p2)

	sword, _ := store.AddItem(ctx, "u1", "wooden_sword", 1, false, "common")

	// 1. Guild create -> join -> donate -> buff applied in loadProfile
	g, err := store.CreateGuild(ctx, "u1", "Knights", "Guild of honor", guildCreateCost)
	if err != nil {
		t.Fatalf("CreateGuild failed: %v", err)
	}
	if err := store.JoinGuild(ctx, "u2", g.ID); err != nil {
		t.Fatalf("JoinGuild failed: %v", err)
	}
	g, lvls, err := store.DonateGuildFund(ctx, "u1", 200)
	if err != nil {
		t.Fatalf("DonateGuildFund failed: %v", err)
	}
	if g.Fund != 200 {
		t.Fatalf("expected guild fund 200, got %d (lvls=%d)", g.Fund, lvls)
	}

	// 2. PvP Duel: accept -> turn -> forfeit -> record wins/losses
	duel, err := h.createDuel(ctx, "u1", "u2")
	if err != nil {
		t.Fatalf("createDuel failed: %v", err)
	}
	duel.Accept()
	if _, err := duel.ExecuteTurn("u1", "attack", "", h.rng); err != nil {
		t.Fatalf("duel attack failed: %v", err)
	}
	finished, err := duel.ExecuteTurn("u2", "forfeit", "", h.rng)
	if err != nil || !finished {
		t.Fatalf("expected duel finished on forfeit, got finished=%v err=%v", finished, err)
	}
	snap := duel.Snapshot()
	if err := store.RecordDuelResult(ctx, snap.WinnerID, snap.LoserID, duelGoldReward); err != nil {
		t.Fatalf("RecordDuelResult failed: %v", err)
	}
	w, _ := store.GetPlayer(ctx, "u1")
	if w.DuelWins != 1 {
		t.Fatalf("expected Alice duel_wins=1, got %d", w.DuelWins)
	}

	// 3. World Boss attack & reward distribution
	boss, spawned := h.spawnGlobalWorldBoss()
	if !spawned || boss == nil {
		t.Fatal("expected world boss to spawn")
	}
	boss.HP = 10
	p1Loaded, s1, _, _ := h.loadProfile(ctx, "u1")
	res, err := boss.Attack(p1Loaded, s1, true, h.rng)
	if err != nil || !res.Defeated {
		t.Fatalf("expected boss defeated, got res=%+v err=%v", res, err)
	}
	note := h.distributeBossRewards(ctx, boss)
	if note == "" {
		t.Fatal("expected reward summary")
	}

	// 4. Trade (anti-scam reset + atomic swap)
	trade := engine.NewTradeState("u1", "Alice", "u2", "Bob")
	_ = trade.SetGold("u2", 50)
	_ = trade.ToggleItem("u1", sword.ID)
	both, err := trade.Confirm("u1")
	if err != nil || both {
		t.Fatalf("expected single confirm, got both=%v err=%v", both, err)
	}
	// Modifying offer must reset confirmations!
	_ = trade.SetGold("u2", 60)
	if trade.Snapshot().ConfirmA || trade.Snapshot().ConfirmB {
		t.Fatal("expected trade confirmations reset on offer change")
	}
	_, _ = trade.Confirm("u1")
	both, err = trade.Confirm("u2")
	if err != nil || !both {
		t.Fatalf("expected both confirmed, got both=%v err=%v", both, err)
	}
	if err := store.ExecuteTradeTx(ctx, "u1", "u2", 0, 60, []int64{sword.ID}, nil); err != nil {
		t.Fatalf("ExecuteTradeTx failed: %v", err)
	}
	movedSword, err := store.GetInventoryItem(ctx, "u2", sword.ID)
	if err != nil || movedSword.UserID != "u2" {
		t.Fatalf("expected sword transferred to u2, got %+v (err=%v)", movedSword, err)
	}

	// 5. Leaderboard sorting by level, power, gold, tower
	for _, cat := range []string{"level", "power", "gold", "tower"} {
		entries, err := h.buildLeaderboard(ctx, cat)
		if err != nil || len(entries) != 2 {
			t.Fatalf("leaderboard %q failed: len=%d err=%v", cat, len(entries), err)
		}
	}
}
