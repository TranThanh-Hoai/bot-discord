package model

import "testing"

func TestClassesCatalog(t *testing.T) {
	all := AllClasses()
	if len(all) != 4 {
		t.Fatalf("expected 4 classes, got %d", len(all))
	}

	for _, c := range all {
		got, ok := GetClass(c.ID)
		if !ok {
			t.Fatalf("GetClass(%q) returned not found", c.ID)
		}
		if got.BaseHP <= 0 || got.BaseATK <= 0 || got.BaseDEF < 0 {
			t.Errorf("class %q has invalid base stats: %+v", c.ID, got)
		}
		if got.StarterSkill.ID == "" || got.StarterSkill.MPCost <= 0 || got.StarterSkill.Multiplier <= 1.0 {
			t.Errorf("class %q has invalid starter skill: %+v", c.ID, got.StarterSkill)
		}
	}
}

func TestItemsCatalog(t *testing.T) {
	all := AllItems()
	if len(all) == 0 {
		t.Fatal("expected non-empty item catalog")
	}

	shop := ShopItems()
	if len(shop) == 0 {
		t.Fatal("expected non-empty shop items")
	}

	for _, item := range all {
		got, ok := GetItem(item.ID)
		if !ok {
			t.Fatalf("GetItem(%q) not found", item.ID)
		}
		if got.BuyPrice <= 0 {
			t.Errorf("item %q must have positive buy price", item.ID)
		}
		if got.IsEquipment() && got.Stackable {
			t.Errorf("equipment %q should not be stackable", item.ID)
		}
		if got.IsConsumable() && !got.Stackable {
			t.Errorf("consumable %q should be stackable", item.ID)
		}
	}

	if len(ItemIDsBySlot(SlotWeapon)) == 0 {
		t.Error("expected at least one weapon in catalog")
	}
	if len(ItemIDsBySlot(SlotArmor)) == 0 {
		t.Error("expected at least one armor in catalog")
	}
	if len(ItemIDsBySlot(SlotAccessory)) == 0 {
		t.Error("expected at least one accessory in catalog")
	}
}

func TestMonstersCatalogIntegrity(t *testing.T) {
	all := AllMonsters()
	if len(all) == 0 {
		t.Fatal("expected non-empty monster catalog")
	}

	for _, m := range all {
		if m.HP <= 0 || m.ATK <= 0 || m.ExpReward <= 0 || m.GoldMin <= 0 || m.GoldMax < m.GoldMin {
			t.Errorf("monster %q has invalid stats/rewards: %+v", m.ID, m)
		}
		for _, drop := range m.Drops {
			if _, ok := GetItem(drop.ItemID); !ok {
				t.Errorf("monster %q references unknown drop item %q", m.ID, drop.ItemID)
			}
			if drop.Chance <= 0 || drop.Chance > 1 {
				t.Errorf("monster %q drop %q has invalid chance %v", m.ID, drop.ItemID, drop.Chance)
			}
			if drop.MinQty <= 0 || drop.MaxQty < drop.MinQty {
				t.Errorf("monster %q drop %q has invalid qty range [%d,%d]", m.ID, drop.ItemID, drop.MinQty, drop.MaxQty)
			}
		}
	}

	for lvl := 1; lvl <= 20; lvl++ {
		pool := MonstersForLevel(lvl)
		if len(pool) == 0 {
			t.Fatalf("expected monsters available for level %d", lvl)
		}
	}
}
