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

func TestPhase5ACraftReforgeAdvance(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	p, _ := engine.NewPlayer("u1", "Artisan", model.ClassWarrior)
	p.Gold = 2000
	p.Level = 10
	if err := store.CreatePlayer(ctx, p); err != nil {
		t.Fatalf("CreatePlayer: %v", err)
	}

	// Give crafting materials
	_, _ = store.AddItem(ctx, "u1", "upgrade_stone", 10, true, string(model.RarityCommon))
	_, _ = store.AddItem(ctx, "u1", "rare_essence", 3, true, string(model.RarityEpic))

	// Craft flame_blade
	if _, err := h.performCraft(ctx, "u1", "craft_flame_blade"); err != nil {
		t.Fatalf("performCraft: %v", err)
	}
	inv, _ := store.GetInventory(ctx, "u1")
	var bladeID int64
	for _, it := range inv {
		if it.ItemID == "flame_blade" {
			bladeID = it.ID
		}
	}
	if bladeID == 0 {
		t.Fatalf("crafted flame_blade not found in inventory")
	}

	// Reforge flame_blade substats
	if _, err := h.performReforge(ctx, "u1", bladeID); err != nil {
		t.Fatalf("performReforge: %v", err)
	}

	// Advance subclass (reject wrong base class first)
	if _, err := h.performAdvance(ctx, "u1", model.SubclassArchmage); err == nil {
		t.Fatalf("expected error advancing warrior into archmage")
	}
	sc, err := h.performAdvance(ctx, "u1", model.SubclassPaladin)
	if err != nil {
		t.Fatalf("performAdvance paladin: %v", err)
	}

	// Verify subclass bonus & signature skill unlocked in battle
	loaded, stats, _, err := h.loadProfile(ctx, "u1")
	if err != nil {
		t.Fatalf("loadProfile: %v", err)
	}
	if stats.MaxHP <= loaded.MaxHP {
		t.Fatalf("expected Paladin bonus HP in effective stats")
	}
	battle := engine.NewBattle(loaded, stats, h.rng)
	foundSkill := false
	for _, sk := range battle.UnlockedSkills() {
		if sk.ID == sc.Skill.ID {
			foundSkill = true
		}
	}
	if !foundSkill {
		t.Fatalf("expected subclass skill %q to be unlocked in battle", sc.Skill.ID)
	}

	// Verify achievement auto-unlocked
	achs, _ := store.GetPlayerAchievements(ctx, "u1")
	if !achs["ach_advance"].Unlocked {
		t.Fatalf("expected ach_advance to be unlocked")
	}
}

func TestPhase5BMarketAntiDupeAndTax(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	seller, _ := engine.NewPlayer("s1", "Seller", model.ClassMage)
	seller.Gold = 100
	buyer, _ := engine.NewPlayer("b1", "Buyer", model.ClassAssassin)
	buyer.Gold = 1000
	_ = store.CreatePlayer(ctx, seller)
	_ = store.CreatePlayer(ctx, buyer)

	meta := `{"substats":{"atk":9,"crit":0.05}}`
	item, err := store.AddItemWithMeta(ctx, "s1", "flame_blade", 1, false, string(model.RarityEpic), meta)
	if err != nil {
		t.Fatalf("AddItemWithMeta: %v", err)
	}
	// Set upgrade_level=4
	_, _ = store.UpgradeItemTx(ctx, "s1", item.ID, 0, "", 0, "", false, 4)

	listing, err := store.ListMarketItemTx(ctx, "s1", item.ID, 400, 7*24*time.Hour)
	if err != nil {
		t.Fatalf("ListMarketItemTx: %v", err)
	}

	// Seller cannot buy own listing
	if _, _, _, err := store.BuyMarketListingTx(ctx, "s1", listing.ID, storage.MarketTaxRate); err != storage.ErrCannotBuyOwnListing {
		t.Fatalf("expected ErrCannotBuyOwnListing, got %v", err)
	}

	// Buyer purchases listing (5% tax of 400 = 20; seller gets 380)
	_, tax, proceeds, err := store.BuyMarketListingTx(ctx, "b1", listing.ID, storage.MarketTaxRate)
	if err != nil {
		t.Fatalf("BuyMarketListingTx: %v", err)
	}
	if tax != 20 || proceeds != 380 {
		t.Fatalf("expected tax=20 proceeds=380, got %d/%d", tax, proceeds)
	}

	// Double-buy must fail
	if _, _, _, err := store.BuyMarketListingTx(ctx, "b1", listing.ID, storage.MarketTaxRate); err != storage.ErrListingNotActive {
		t.Fatalf("expected ErrListingNotActive on double buy, got %v", err)
	}

	// Buyer received exact copy with upgrade_level=4, rarity=epic, metadata intact
	bInv, _ := store.GetInventory(ctx, "b1")
	if len(bInv) != 1 || bInv[0].UpgradeLevel != 4 || bInv[0].Rarity != string(model.RarityEpic) || bInv[0].MetadataJSON != meta {
		t.Fatalf("buyer item mismatch: %+v", bInv)
	}

	// Seller balance updated
	sAfter, _ := store.GetPlayer(ctx, "s1")
	if sAfter.Gold != 480 {
		t.Fatalf("expected seller gold 480, got %d", sAfter.Gold)
	}

	// Cancel listing returns item
	listing2, err := store.ListMarketItemTx(ctx, "b1", bInv[0].ID, 500, 7*24*time.Hour)
	if err != nil {
		t.Fatalf("ListMarketItemTx cancel test: %v", err)
	}
	if _, err := store.CancelMarketListingTx(ctx, "b1", listing2.ID); err != nil {
		t.Fatalf("CancelMarketListingTx: %v", err)
	}
	bInv2, _ := store.GetInventory(ctx, "b1")
	if len(bInv2) != 1 || bInv2[0].UpgradeLevel != 4 {
		t.Fatalf("expected cancelled item returned with upgrade_level=4, got %+v", bInv2)
	}
}

func TestPhase5CPetsAndAchievements(t *testing.T) {
	store, err := storage.NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer store.Close()

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), nil)
	ctx := context.Background()

	p, _ := engine.NewPlayer("p1", "Tamer", model.ClassArcher)
	p.Gold = 1000
	_ = store.CreatePlayer(ctx, p)

	_, statsBefore, _, _ := h.loadProfile(ctx, "p1")
	pet, _, err := store.BuyPetTx(ctx, "p1", "wolf_pup", "Sói Con", 300)
	if err != nil {
		t.Fatalf("BuyPetTx: %v", err)
	}
	if !pet.Active {
		t.Fatalf("first pet should auto-equip")
	}

	// Level up pet via battle EXP
	lvls, err := store.AddActivePetExp(ctx, "p1", 100, model.MaxPetLevel, model.PetExpToNextLevel)
	if err != nil || lvls < 1 {
		t.Fatalf("expected pet level up, got lvls=%d err=%v", lvls, err)
	}

	_, statsAfter, _, _ := h.loadProfile(ctx, "p1")
	if statsAfter.ATK <= statsBefore.ATK || statsAfter.MaxHP <= statsBefore.MaxHP {
		t.Fatalf("expected pet passive buff to raise ATK/HP (before=%+v after=%+v)", statsBefore, statsAfter)
	}

	// Hunt achievement unlock
	h.recordAchievementEvent(ctx, "p1", model.AchEventHuntWin, 1, false)
	achs, _ := store.GetPlayerAchievements(ctx, "p1")
	if !achs["ach_first_hunt"].Unlocked {
		t.Fatalf("expected ach_first_hunt unlocked")
	}
}
