package commands

import (
	"context"
	"testing"

	"bot-discord/internal/rpg/model"
)

func TestPhase3UpgradeDungeonQuestLoop(t *testing.T) {
	h, store := newTestRPGHandler(t)
	ctx := context.Background()
	userID := "p3-user"

	if _, _, err := h.createCharacter(ctx, userID, "Forge", model.ClassWarrior); err != nil {
		t.Fatalf("createCharacter failed: %v", err)
	}
	// Seed gold, materials & weapon
	p, _ := store.GetPlayer(ctx, userID)
	p.Gold = 500
	p.Level = 5
	_ = store.UpdatePlayer(ctx, p)
	_, _ = store.AddItem(ctx, userID, "upgrade_stone", 5, true, "common")
	_, _ = store.AddItem(ctx, userID, "protection_scroll", 1, true, "rare")
	sword, _ := store.AddItem(ctx, userID, "wooden_sword", 1, false, "common")

	// Upgrade succeeds with stubRNG fValue=0.5 (< 0.90 success rate)
	msg, err := h.performUpgrade(ctx, userID, sword.ID, false)
	if err != nil {
		t.Fatalf("performUpgrade failed: %v", err)
	}
	updated, _ := store.GetInventoryItem(ctx, userID, sword.ID)
	if updated.UpgradeLevel != 1 {
		t.Fatalf("expected upgrade level 1, got %d (%s)", updated.UpgradeLevel, msg)
	}

	// Daily upgrade quest (target=1) should now be claimable!
	claimMsg, err := h.claimQuest(ctx, userID, "daily_upgrade_1")
	if err != nil {
		t.Fatalf("claimQuest daily_upgrade_1 failed: %v", err)
	}
	if claimMsg == "" {
		t.Fatal("expected non-empty claim message")
	}

	// Dungeon full floor flow: monster -> buff -> boss -> floor 1 cleared
	sess, ds, err := h.startDungeon(ctx, userID)
	if err != nil {
		t.Fatalf("startDungeon failed: %v", err)
	}
	ds.Battle.MonsterHP = 1
	dsAfterMon, _, ended, err := h.processDungeonAction(ctx, userID, sess.ID, "attack", "")
	if err != nil || ended || dsAfterMon.Stage != "buff_event" {
		t.Fatalf("expected buff_event after monster kill, got stage=%s ended=%v err=%v", dsAfterMon.Stage, ended, err)
	}

	// Pick first buff -> boss battle
	dsBoss, _, ended, err := h.processDungeonAction(ctx, userID, sess.ID, "buff", dsAfterMon.BuffChoices[0].ID)
	if err != nil || ended || dsBoss.Stage != "boss" {
		t.Fatalf("expected boss stage after buff pick, got stage=%s ended=%v err=%v", dsBoss.Stage, ended, err)
	}
	ds.Battle.MonsterHP = 1
	dsCleared, _, ended, err := h.processDungeonAction(ctx, userID, sess.ID, "attack", "")
	if err != nil || !ended || dsCleared.Stage != "cleared" {
		t.Fatalf("expected dungeon cleared, got stage=%s ended=%v err=%v", dsCleared.Stage, ended, err)
	}
	pAfter, _ := store.GetPlayer(ctx, userID)
	if pAfter.TowerFloor != 1 {
		t.Fatalf("expected tower_floor=1 after clearing floor 1, got %d", pAfter.TowerFloor)
	}
}
