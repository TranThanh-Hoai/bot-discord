package storage

import (
	"context"
	"errors"
	"testing"
)

func seedTestPlayer(t *testing.T, store *Store, userID string, gold int64) {
	t.Helper()
	err := store.CreatePlayer(context.Background(), &Player{
		UserID:     userID,
		Name:       "Tester",
		Class:      "warrior",
		Level:      1,
		Gold:       gold,
		HP:         130,
		MaxHP:      130,
		MP:         30,
		MaxMP:      30,
		ATK:        16,
		DEF:        10,
		CritRate:   0.08,
		Stamina:    100,
		MaxStamina: 100,
	})
	if err != nil {
		t.Fatalf("seedTestPlayer failed: %v", err)
	}
}

func TestInventoryStackableAndConsume(t *testing.T) {
	store, err := NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	seedTestPlayer(t, store, "u1", 100)

	// Adding stackable items merges into one row.
	first, err := store.AddItem(ctx, "u1", "hp_potion_small", 2, true, "common")
	if err != nil {
		t.Fatalf("AddItem 1 failed: %v", err)
	}
	second, err := store.AddItem(ctx, "u1", "hp_potion_small", 3, true, "common")
	if err != nil {
		t.Fatalf("AddItem 2 failed: %v", err)
	}
	if first.ID != second.ID || second.Quantity != 5 {
		t.Fatalf("expected stacked row id=%d qty=5, got id=%d qty=%d", first.ID, second.ID, second.Quantity)
	}

	// Consume 2 -> 3 left.
	if err := store.ConsumeItemByItemID(ctx, "u1", "hp_potion_small", 2); err != nil {
		t.Fatalf("ConsumeItemByItemID failed: %v", err)
	}
	got, err := store.GetInventoryItem(ctx, "u1", first.ID)
	if err != nil || got.Quantity != 3 {
		t.Fatalf("expected qty 3, got %+v (err=%v)", got, err)
	}

	// Remove remaining 3 -> row deleted.
	if err := store.RemoveItemByID(ctx, "u1", first.ID, 3); err != nil {
		t.Fatalf("RemoveItemByID failed: %v", err)
	}
	if _, err := store.GetInventoryItem(ctx, "u1", first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after removing all, got %v", err)
	}
}

func TestInventoryNonStackableAndEquipSwap(t *testing.T) {
	store, err := NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	seedTestPlayer(t, store, "u1", 500)

	sword1, err := store.AddItem(ctx, "u1", "wooden_sword", 1, false, "common")
	if err != nil {
		t.Fatalf("AddItem sword1 failed: %v", err)
	}
	sword2, err := store.AddItem(ctx, "u1", "iron_blade", 1, false, "uncommon")
	if err != nil {
		t.Fatalf("AddItem sword2 failed: %v", err)
	}
	tunic, err := store.AddItem(ctx, "u1", "cloth_tunic", 1, false, "common")
	if err != nil {
		t.Fatalf("AddItem tunic failed: %v", err)
	}

	weaponSlot := []string{"wooden_sword", "iron_blade"}
	armorSlot := []string{"cloth_tunic"}

	// Equip wooden sword & cloth tunic.
	if err := store.SetItemEquipped(ctx, "u1", sword1.ID, true, weaponSlot); err != nil {
		t.Fatalf("equip sword1 failed: %v", err)
	}
	if err := store.SetItemEquipped(ctx, "u1", tunic.ID, true, armorSlot); err != nil {
		t.Fatalf("equip tunic failed: %v", err)
	}

	// Equipping iron blade should automatically unequip wooden sword but keep cloth tunic equipped.
	if err := store.SetItemEquipped(ctx, "u1", sword2.ID, true, weaponSlot); err != nil {
		t.Fatalf("equip sword2 failed: %v", err)
	}

	equipped, err := store.GetEquippedItems(ctx, "u1")
	if err != nil {
		t.Fatalf("GetEquippedItems failed: %v", err)
	}
	if len(equipped) != 2 {
		t.Fatalf("expected 2 equipped items, got %d: %+v", len(equipped), equipped)
	}
	for _, it := range equipped {
		if it.ID == sword1.ID {
			t.Fatalf("expected sword1 to be unequipped after swapping to sword2")
		}
	}

	// Unequip sword2.
	if err := store.SetItemEquipped(ctx, "u1", sword2.ID, false, nil); err != nil {
		t.Fatalf("unequip sword2 failed: %v", err)
	}
	equipped, _ = store.GetEquippedItems(ctx, "u1")
	if len(equipped) != 1 || equipped[0].ID != tunic.ID {
		t.Fatalf("expected only tunic equipped, got %+v", equipped)
	}
}

func TestBuyItemAtomic(t *testing.T) {
	store, err := NewSQLite(":memory:", nil)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	seedTestPlayer(t, store, "u1", 60)

	// Buying item more expensive than gold fails atomically.
	_, err = store.BuyItem(ctx, "u1", "iron_blade", 1, 160, false, "uncommon")
	if !errors.Is(err, ErrInsufficientGold) {
		t.Fatalf("expected ErrInsufficientGold, got %v", err)
	}
	inv, _ := store.GetInventory(ctx, "u1")
	if len(inv) != 0 {
		t.Fatalf("expected empty inventory after failed buy, got %+v", inv)
	}

	// Successful purchase deducts gold and adds item.
	newGold, err := store.BuyItem(ctx, "u1", "hp_potion_small", 2, 50, true, "common")
	if err != nil {
		t.Fatalf("BuyItem failed: %v", err)
	}
	if newGold != 10 {
		t.Fatalf("expected remaining gold 10, got %d", newGold)
	}

	p, _ := store.GetPlayer(ctx, "u1")
	if p.Gold != 10 {
		t.Fatalf("expected persisted gold 10, got %d", p.Gold)
	}
	inv, _ = store.GetInventory(ctx, "u1")
	if len(inv) != 1 || inv[0].Quantity != 2 {
		t.Fatalf("expected 1 stack of qty 2, got %+v", inv)
	}
}
