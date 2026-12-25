package ui

import (
	"strings"
	"testing"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func TestProgressBar(t *testing.T) {
	if got := ProgressBar(0, 100, 10); got != "░░░░░░░░░░" {
		t.Fatalf("unexpected 0%% bar: %q", got)
	}
	if got := ProgressBar(100, 100, 10); got != "██████████" {
		t.Fatalf("unexpected 100%% bar: %q", got)
	}
	if got := ProgressBar(50, 100, 10); got != "█████░░░░░" {
		t.Fatalf("unexpected 50%% bar: %q", got)
	}
	if got := ProgressBar(1, 1000, 10); got != "█░░░░░░░░░" {
		t.Fatalf("expected at least 1 filled block for positive current, got %q", got)
	}
}

func TestViewsAndCustomIDLimits(t *testing.T) {
	p, err := engine.NewPlayer("123456789012345678", "TestHero", model.ClassWarrior)
	if err != nil {
		t.Fatalf("NewPlayer failed: %v", err)
	}

	embed, comps := StartClassSelectView(p.UserID)
	if embed == nil || len(comps) != 1 {
		t.Fatalf("unexpected StartClassSelectView output")
	}
	assertValidCustomIDs(t, comps)

	classDef, _ := model.GetClass(model.ClassWarrior)
	modal := StartNameModal(p.UserID, classDef)
	if len(modal.CustomID) > interactions.MaxCustomIDLength {
		t.Fatalf("modal custom_id too long: %d", len(modal.CustomID))
	}

	stats := engine.ComputeEffectiveStats(p, nil)
	battle := engine.NewBattle(p, stats, nil)
	bEmbed, bComps := BattleView("0123456789abcdef", battle, "", false)
	if bEmbed == nil || len(bComps) != 1 {
		t.Fatalf("unexpected BattleView output")
	}
	assertValidCustomIDs(t, bComps)

	shopEmbed, shopComps := ShopView(p.UserID, p, model.ShopItems(), 1, "")
	if shopEmbed == nil || len(shopComps) < 2 {
		t.Fatalf("expected shop select menu and pagination row")
	}
	assertValidCustomIDs(t, shopComps)

	invItems := []storage.InventoryItem{
		{ID: 1, UserID: p.UserID, ItemID: "hp_potion_small", Quantity: 3},
		{ID: 2, UserID: p.UserID, ItemID: "wooden_sword", Quantity: 1, Equipped: true},
	}
	invEmbed, invComps := InventoryView(p.UserID, p, invItems, 1, "Đã trang bị")
	if invEmbed == nil || !strings.Contains(invEmbed.Description, "Đã trang bị") {
		t.Fatalf("expected notice in InventoryView")
	}
	assertValidCustomIDs(t, invComps)

	profEmbed := ProfileEmbed(p, stats, invItems)
	if profEmbed == nil || len(profEmbed.Fields) != 3 {
		t.Fatalf("unexpected ProfileEmbed fields: %+v", profEmbed)
	}
}

func assertValidCustomIDs(t *testing.T, rows []discordgo.MessageComponent) {
	t.Helper()
	for _, r := range rows {
		ar, ok := r.(discordgo.ActionsRow)
		if !ok {
			continue
		}
		for _, c := range ar.Components {
			switch v := c.(type) {
			case discordgo.Button:
				if len(v.CustomID) > interactions.MaxCustomIDLength {
					t.Errorf("button custom_id too long (%d): %q", len(v.CustomID), v.CustomID)
				}
			case discordgo.SelectMenu:
				if len(v.CustomID) > interactions.MaxCustomIDLength {
					t.Errorf("select custom_id too long (%d): %q", len(v.CustomID), v.CustomID)
				}
			}
		}
	}
}
