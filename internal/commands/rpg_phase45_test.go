package commands

import (
	"context"
	"testing"
	"time"

	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/storage"
)

func TestPhase45SellAndSalvage(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Tester", model.ClassWarrior)
	if err := store.CreatePlayer(ctx, p); err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}

	sword, err := store.AddItem(ctx, "u1", "iron_blade", 1, false, string(model.RarityRare))
	if err != nil {
		t.Fatalf("AddItem sword: %v", err)
	}

	// Equip sword: selling and salvaging must fail
	if err := store.SetItemEquipped(ctx, "u1", sword.ID, true, nil); err != nil {
		t.Fatalf("SetItemEquipped: %v", err)
	}
	if _, err := h.sellInventoryItem(ctx, "u1", sword.ID, 1); err == nil {
		t.Fatalf("expected error when selling equipped item")
	}
	if _, err := h.salvageInventoryItem(ctx, "u1", sword.ID); err == nil {
		t.Fatalf("expected error when salvaging equipped item")
	}

	// Unequip and salvage
	if err := store.SetItemEquipped(ctx, "u1", sword.ID, false, nil); err != nil {
		t.Fatalf("unequip: %v", err)
	}
	msg, err := h.salvageInventoryItem(ctx, "u1", sword.ID)
	if err != nil {
		t.Fatalf("salvageInventoryItem: %v", err)
	}
	if msg == "" {
		t.Fatalf("expected non-empty salvage message")
	}
	stones, err := store.CountItemQuantity(ctx, "u1", "upgrade_stone")
	if err != nil || stones < 3 {
		t.Fatalf("expected >=3 upgrade_stone from rare salvage, got %d (err=%v)", stones, err)
	}

	// Sell potion
	pot, _ := store.AddItem(ctx, "u1", "hp_potion_small", 3, true, string(model.RarityCommon))
	beforeGold, _ := store.GetPlayer(ctx, "u1")
	if _, err := h.sellInventoryItem(ctx, "u1", pot.ID, 1); err != nil {
		t.Fatalf("sellInventoryItem: %v", err)
	}
	afterGold, _ := store.GetPlayer(ctx, "u1")
	if afterGold.Gold != beforeGold.Gold+10 {
		t.Fatalf("expected gold %d, got %d", beforeGold.Gold+10, afterGold.Gold)
	}
}

func TestPhase45ShopBulkBuyAndHuntZone(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Shopper", model.ClassArcher)
	p.Gold = 500
	if err := store.CreatePlayer(ctx, p); err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}

	// Stackable x5
	if _, err := h.buyShopItemQty(ctx, "u1", "hp_potion_small", 5); err != nil {
		t.Fatalf("buyShopItemQty x5: %v", err)
	}
	qty, _ := store.CountItemQuantity(ctx, "u1", "hp_potion_small")
	if qty != 5 {
		t.Fatalf("expected 5 potions, got %d", qty)
	}
	after, _ := store.GetPlayer(ctx, "u1")
	if after.Gold != 375 {
		t.Fatalf("expected 375 gold left, got %d", after.Gold)
	}

	// Non-stackable clamped to x1
	if _, err := h.buyShopItemQty(ctx, "u1", "wooden_sword", 10); err != nil {
		t.Fatalf("buyShopItemQty non-stackable: %v", err)
	}
	after2, _ := store.GetPlayer(ctx, "u1")
	if after2.Gold != 325 {
		t.Fatalf("expected 325 gold left (single sword), got %d", after2.Gold)
	}

	// Hunt in specific zone
	zones := model.AllZones()
	targetZone := zones[len(zones)-1]
	sess, battle, err := h.startHuntInZone(ctx, "u1", targetZone)
	if err != nil {
		t.Fatalf("startHuntInZone: %v", err)
	}
	defer h.sessions.End(sess.ID)
	if battle.MonsterZone != targetZone {
		t.Fatalf("expected zone %q, got %q", targetZone, battle.MonsterZone)
	}
}

func TestPhase45GuildAdminAndSocialCleanup(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	p1, _ := engine.NewPlayer("l1", "Leader", model.ClassWarrior)
	p1.Gold = 1000
	p2, _ := engine.NewPlayer("m1", "Member", model.ClassMage)
	p2.Gold = 500
	_ = store.CreatePlayer(ctx, p1)
	_ = store.CreatePlayer(ctx, p2)

	g, err := store.CreateGuild(ctx, "l1", "Phoenix", "Test", 200)
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	if err := store.JoinGuild(ctx, "m1", g.ID); err != nil {
		t.Fatalf("JoinGuild: %v", err)
	}
	if _, _, err := store.DonateGuildFund(ctx, "l1", 100); err != nil {
		t.Fatalf("DonateGuildFund: %v", err)
	}

	// Non-leader cannot kick or spend fund
	if err := store.KickGuildMember(ctx, "m1", "l1"); err != storage.ErrNotGuildLeader {
		t.Fatalf("expected ErrNotGuildLeader, got %v", err)
	}
	if _, _, err := store.SpendGuildFund(ctx, "m1", 50, 25); err != storage.ErrNotGuildLeader {
		t.Fatalf("expected ErrNotGuildLeader, got %v", err)
	}

	// Leader spends fund
	updatedG, _, err := store.SpendGuildFund(ctx, "l1", 50, 25)
	if err != nil {
		t.Fatalf("SpendGuildFund: %v", err)
	}
	if updatedG.Fund != 50 {
		t.Fatalf("expected guild fund 50, got %d", updatedG.Fund)
	}

	// Transfer leader & old leader can now be kicked
	if err := store.TransferGuildLeader(ctx, "l1", "m1"); err != nil {
		t.Fatalf("TransferGuildLeader: %v", err)
	}
	if err := store.KickGuildMember(ctx, "m1", "l1"); err != nil {
		t.Fatalf("KickGuildMember by new leader: %v", err)
	}

	// Social cleanup loop evicts expired trade & duel
	trade := engine.NewTradeState("l1", "Leader", "m1", "Member")
	trade.CreatedAt = time.Now().UTC().Add(-20 * time.Minute)
	duel := engine.NewDuelState(p1, model.EffectiveStats{}, p2, model.EffectiveStats{})
	duel.CreatedAt = time.Now().UTC().Add(-20 * time.Minute)
	h.socialMu.Lock()
	h.trades[trade.ID] = trade
	h.duels[duel.ID] = duel
	h.socialMu.Unlock()

	h.cleanupExpiredSocial(time.Now().UTC())
	h.socialMu.RLock()
	leftTrades := len(h.trades)
	leftDuels := len(h.duels)
	h.socialMu.RUnlock()
	if leftTrades != 0 || leftDuels != 0 {
		t.Fatalf("expected 0 trades and 0 duels after cleanup, got %d/%d", leftTrades, leftDuels)
	}
}
