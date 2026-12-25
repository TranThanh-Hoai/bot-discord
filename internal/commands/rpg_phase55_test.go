package commands

import (
	"context"
	"strings"
	"testing"
	"time"

	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func TestPhase55GuildRaidPersistentCooldown(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	h.now = func() time.Time { return baseNow }
	ctx := context.Background()

	p, _ := engine.NewPlayer("g1", "Leader", model.ClassWarrior)
	p.Gold = 500
	_ = store.CreatePlayer(ctx, p)
	g, err := store.CreateGuild(ctx, "g1", "Guardians", "Raid test", guildCreateCost)
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}

	// First spawn succeeds
	boss1, created, rem, err := h.startOrGetGuildRaid(ctx, g.ID, g.Level)
	if err != nil || !created || rem != 0 || boss1 == nil {
		t.Fatalf("expected initial guild raid spawn, got created=%v rem=%v err=%v", created, rem, err)
	}

	// While active, another member calling /guild raid joins the same active boss
	bossSame, created2, rem2, err := h.startOrGetGuildRaid(ctx, g.ID, g.Level)
	if err != nil || created2 || rem2 != 0 || bossSame.ID != boss1.ID {
		t.Fatalf("expected active boss reused, got created=%v rem=%v err=%v", created2, rem2, err)
	}

	// Defeat boss -> immediate re-spawn must be blocked by persistent cooldown
	boss1.HP = 1
	pLoaded, stats, _, _ := h.loadProfile(ctx, "g1")
	res, err := boss1.Attack(pLoaded, stats, false, h.rng)
	if err != nil || !res.Defeated {
		t.Fatalf("expected guild boss defeated, got res=%+v err=%v", res, err)
	}

	bossBlocked, created3, rem3, err := h.startOrGetGuildRaid(ctx, g.ID, g.Level)
	if err != nil || created3 || bossBlocked != nil || rem3 <= 0 {
		t.Fatalf("expected cooldown block after defeat, got boss=%v created=%v rem=%v err=%v", bossBlocked, created3, rem3, err)
	}

	// Simulate bot restart with a fresh RPGHandler sharing the same SQLite store
	hRestarted := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	hRestarted.now = func() time.Time { return baseNow.Add(30 * time.Minute) }
	_, _, remAfterRestart, err := hRestarted.startOrGetGuildRaid(ctx, g.ID, g.Level)
	if err != nil || remAfterRestart < 29*time.Minute {
		t.Fatalf("expected persistent cooldown (~30m) across restart, got rem=%v err=%v", remAfterRestart, err)
	}

	// After cooldown elapses, new raid can be spawned
	hRestarted.now = func() time.Time { return baseNow.Add(guildRaidCooldown + time.Minute) }
	bossNext, createdNext, remNext, err := hRestarted.startOrGetGuildRaid(ctx, g.ID, g.Level)
	if err != nil || !createdNext || remNext != 0 || bossNext == nil {
		t.Fatalf("expected spawn after cooldown elapsed, got created=%v rem=%v err=%v", createdNext, remNext, err)
	}
}

func TestPhase55MarketPartialQtyStackMergeAndExpiryRefund(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	seller, _ := engine.NewPlayer("s1", "Seller", model.ClassMage)
	seller.Gold = 100
	buyer, _ := engine.NewPlayer("b1", "Buyer", model.ClassArcher)
	buyer.Gold = 2000
	_ = store.CreatePlayer(ctx, seller)
	_ = store.CreatePlayer(ctx, buyer)

	// Seller owns 10 upgrade_stone, buyer owns 3 upgrade_stone
	stones, err := store.AddItem(ctx, "s1", "upgrade_stone", 10, true, string(model.RarityCommon))
	if err != nil {
		t.Fatalf("AddItem seller stones: %v", err)
	}
	_, _ = store.AddItem(ctx, "b1", "upgrade_stone", 3, true, string(model.RarityCommon))

	// Listing more than owned fails
	if _, err := store.ListMarketItemQtyTx(ctx, "s1", stones.ID, 15, 200, marketTTL); err != storage.ErrInsufficientQuantity {
		t.Fatalf("expected ErrInsufficientQuantity, got %v", err)
	}

	// Partial list: 4 out of 10
	ml, err := store.ListMarketItemQtyTx(ctx, "s1", stones.ID, 4, 200, marketTTL)
	if err != nil {
		t.Fatalf("ListMarketItemQtyTx: %v", err)
	}
	if ml.Quantity != 4 {
		t.Fatalf("expected listing quantity 4, got %d", ml.Quantity)
	}
	sellerLeft, _ := store.CountItemQuantity(ctx, "s1", "upgrade_stone")
	if sellerLeft != 6 {
		t.Fatalf("expected 6 stones left in seller inventory, got %d", sellerLeft)
	}

	// Buyer purchases 4 stones -> merges cleanly into buyer's existing stack (3 + 4 = 7 in 1 row)
	if _, _, _, err := store.BuyMarketListingTx(ctx, "b1", ml.ID, storage.MarketTaxRate); err != nil {
		t.Fatalf("BuyMarketListingTx: %v", err)
	}
	bInv, _ := store.GetInventory(ctx, "b1")
	if len(bInv) != 1 || bInv[0].Quantity != 7 {
		t.Fatalf("expected buyer stones merged into single stack of 7, got %+v", bInv)
	}

	// Test automatic expiry refund preserving upgrade_level, rarity & metadata
	meta := `{"substats":{"atk":12,"crit":0.06}}`
	blade, err := store.AddItemWithMeta(ctx, "s1", "flame_blade", 1, false, string(model.RarityEpic), meta)
	if err != nil {
		t.Fatalf("AddItemWithMeta: %v", err)
	}
	_, _ = store.UpgradeItemTx(ctx, "s1", blade.ID, 0, "", 0, "", false, 6)

	mlExp, err := store.ListMarketItemQtyTx(ctx, "s1", blade.ID, 1, 500, 1*time.Hour)
	if err != nil {
		t.Fatalf("ListMarketItemQtyTx blade: %v", err)
	}

	// Trigger cleanup 2 hours later -> listing expires and blade is refunded intact
	future := time.Now().UTC().Add(2 * time.Hour)
	h.cleanupExpiredSocial(future)

	mlAfter, err := store.GetMarketListing(ctx, mlExp.ID)
	if err != nil || mlAfter.Status != "expired" {
		t.Fatalf("expected listing status 'expired', got %+v err=%v", mlAfter, err)
	}
	sInv, _ := store.GetInventory(ctx, "s1")
	foundBlade := false
	for _, it := range sInv {
		if it.ItemID == "flame_blade" {
			foundBlade = true
			if it.UpgradeLevel != 6 || it.Rarity != string(model.RarityEpic) || it.MetadataJSON != meta {
				t.Fatalf("refunded blade lost attributes: %+v", it)
			}
		}
	}
	if !foundBlade {
		t.Fatalf("expected expired flame_blade refunded to seller inventory: %+v", sInv)
	}

	// Second expiry run must be idempotent (no duplicate item)
	refundedAgain, err := store.ExpireMarketListingsTx(ctx, future.Add(time.Hour))
	if err != nil || refundedAgain != 0 {
		t.Fatalf("expected 0 refunded on second run, got %d err=%v", refundedAgain, err)
	}
}

func TestPhase55MarketBrowseFilterSortAndQuickBuyUI(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	s1, _ := engine.NewPlayer("s1", "Merchant", model.ClassWarrior)
	_ = store.CreatePlayer(ctx, s1)

	i1, _ := store.AddItem(ctx, "s1", "flame_blade", 1, false, string(model.RarityRare))
	i2, _ := store.AddItem(ctx, "s1", "dragon_plate", 1, false, string(model.RarityLegendary))
	i3, _ := store.AddItem(ctx, "s1", "upgrade_stone", 5, true, string(model.RarityCommon))

	_, _ = store.ListMarketItemQtyTx(ctx, "s1", i1.ID, 1, 300, marketTTL)
	_, _ = store.ListMarketItemQtyTx(ctx, "s1", i2.ID, 1, 900, marketTTL)
	_, _ = store.ListMarketItemQtyTx(ctx, "s1", i3.ID, 5, 100, marketTTL)

	// Sort price_asc
	fAsc, _ := buildMarketFilter("", "", "price_asc")
	asc, err := store.ListActiveMarketListingsFiltered(ctx, fAsc, 0, 10)
	if err != nil || len(asc) != 3 || asc[0].Price != 100 || asc[2].Price != 900 {
		t.Fatalf("expected ascending prices 100..900, got %+v err=%v", asc, err)
	}

	// Sort price_desc
	fDesc, _ := buildMarketFilter("", "", "price_desc")
	desc, err := store.ListActiveMarketListingsFiltered(ctx, fDesc, 0, 10)
	if err != nil || len(desc) != 3 || desc[0].Price != 900 || desc[2].Price != 100 {
		t.Fatalf("expected descending prices 900..100, got %+v err=%v", desc, err)
	}

	// Filter by rarity
	fRare, _ := buildMarketFilter("legendary", "", "newest")
	leg, err := store.ListActiveMarketListingsFiltered(ctx, fRare, 0, 10)
	if err != nil || len(leg) != 1 || leg[0].ItemID != "dragon_plate" {
		t.Fatalf("expected only dragon_plate for legendary filter, got %+v err=%v", leg, err)
	}

	// Search by Vietnamese item name
	fSearch, _ := buildMarketFilter("", "Hỏa Kiếm", "newest")
	found, err := store.ListActiveMarketListingsFiltered(ctx, fSearch, 0, 10)
	if err != nil || len(found) != 1 || found[0].ItemID != "flame_blade" {
		t.Fatalf("expected flame_blade for Vietnamese search, got %+v err=%v", found, err)
	}

	// Search with no matching item returns empty (not all listings!)
	fNone, _ := buildMarketFilter("", "khongtontai123", "newest")
	none, err := store.ListActiveMarketListingsFiltered(ctx, fNone, 0, 10)
	if err != nil || len(none) != 0 {
		t.Fatalf("expected 0 listings for unmatched search, got %d err=%v", len(none), err)
	}

	// Browse embed renders quick-buy select menu and respects 100-char custom_id limit even with long Unicode search
	embed, comps := h.renderMarketBrowse(ctx, 1, "", "", "price_asc", "")
	if embed == nil || len(comps) == 0 {
		t.Fatalf("expected browse embed and quick-buy component")
	}
	row, ok := comps[0].(discordgo.ActionsRow)
	if !ok || len(row.Components) == 0 {
		t.Fatalf("expected ActionsRow with quick-buy select menu")
	}
	sm, ok := row.Components[0].(discordgo.SelectMenu)
	if !ok || !strings.HasPrefix(sm.CustomID, "rpg:market:quickbuy:") || len(sm.Options) != 3 {
		t.Fatalf("unexpected quick-buy select menu: %+v", sm)
	}
	longUnicode := sanitizeMarketSearch("Trang Bị Huyền Thoại Cực Kỳ Dài Với Nhiều Ký Tự Tiếng Việt:Test")
	if strings.Contains(longUnicode, ":") || len(longUnicode) > marketSearchMaxByte {
		t.Fatalf("sanitizeMarketSearch failed bounds: %q (len=%d)", longUnicode, len(longUnicode))
	}
}

func TestPhase55BossStatusMessageAndCountdown(t *testing.T) {
	h := NewRPGHandler(nil, cooldown.NewManager(), session.NewManager(), nil)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	// Without scheduler configured: must NOT tell user to run /boss spawn
	msgNoSched := h.worldBossStatusMessage(now)
	if strings.Contains(msgNoSched, "/boss spawn") {
		t.Fatalf("worldBossStatusMessage should not suggest locked /boss spawn: %q", msgNoSched)
	}

	// With nextWorldBossAt set: displays countdown
	h.socialMu.Lock()
	h.nextWorldBossAt = now.Add(45 * time.Minute)
	h.socialMu.Unlock()
	msgCountdown := h.worldBossStatusMessage(now)
	if !strings.Contains(msgCountdown, "45 phút") || strings.Contains(msgCountdown, "/boss spawn") {
		t.Fatalf("expected countdown message without /boss spawn, got: %q", msgCountdown)
	}
}
