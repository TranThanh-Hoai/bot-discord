package commands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/storage"
)

type stubRNG struct {
	mu     sync.Mutex
	fValue float64
	iValue int
}

func (r *stubRNG) Float64() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fValue
}

func (r *stubRNG) Intn(n int) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 {
		return 0
	}
	return r.iValue % n
}

func newTestRPGHandler(t *testing.T) (*RPGHandler, *storage.Store) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := storage.NewSQLite(":memory:", log)
	if err != nil {
		t.Fatalf("NewSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := NewRPGHandler(store, cooldown.NewManager(), session.NewManager(), log)
	h.rng = &stubRNG{fValue: 0.5, iValue: 0}
	return h, store
}

func TestRPGCommandsAndRouterRegistration(t *testing.T) {
	h, _ := newTestRPGHandler(t)
	cmds := h.Commands()
	expected := map[string]bool{
		"help":        false,
		"start":       false,
		"profile":     false,
		"hunt":        false,
		"inventory":   false,
		"shop":        false,
		"daily":       false,
		"upgrade":     false,
		"craft":       false,
		"reforge":     false,
		"advance":     false,
		"dungeon":     false,
		"quest":       false,
		"duel":        false,
		"boss":        false,
		"trade":       false,
		"market":      false,
		"leaderboard": false,
		"guild":       false,
		"achievement": false,
		"pet":         false,
	}
	for _, c := range cmds {
		if _, ok := expected[c.Definition.Name]; !ok {
			t.Errorf("unexpected RPG command %q", c.Definition.Name)
		}
		expected[c.Definition.Name] = true
	}
	for name, found := range expected {
		if !found {
			t.Errorf("missing expected RPG command %q", name)
		}
	}

	router := interactions.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.RegisterInteractions(router)
}

func TestPhase2CoreRPGLoop(t *testing.T) {
	h, store := newTestRPGHandler(t)
	ctx := context.Background()
	userID := "player-1"

	// 1. /start -> create character + starter potions
	player, classDef, err := h.createCharacter(ctx, userID, "Arthas", model.ClassWarrior)
	if err != nil {
		t.Fatalf("createCharacter failed: %v", err)
	}
	if classDef.ID != model.ClassWarrior || player.Gold != engine.StartingGold {
		t.Fatalf("unexpected character created: %+v", player)
	}
	// Duplicate creation blocked
	if _, _, err := h.createCharacter(ctx, userID, "Dup", model.ClassMage); !errors.Is(err, errPlayerAlreadyExists) {
		t.Fatalf("expected errPlayerAlreadyExists, got %v", err)
	}

	// 2. /daily -> claim reward + streak check
	day1 := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return day1 }

	pAfterDaily, eval, err := h.claimDaily(ctx, userID)
	if err != nil || !eval.Eligible || eval.NewStreak != 1 {
		t.Fatalf("first daily failed: eval=%+v err=%v", eval, err)
	}
	if pAfterDaily.Gold != engine.StartingGold+100 {
		t.Fatalf("expected gold %d, got %d", engine.StartingGold+100, pAfterDaily.Gold)
	}
	// Same day claim should not be eligible
	_, evalAgain, err := h.claimDaily(ctx, userID)
	if err != nil || evalAgain.Eligible {
		t.Fatalf("expected same-day daily ineligible, got eval=%+v err=%v", evalAgain, err)
	}

	// 3. /hunt -> start battle, block concurrent battle, block mid-battle inventory edit
	sess, battle, err := h.startHunt(ctx, userID)
	if err != nil {
		t.Fatalf("startHunt failed: %v", err)
	}
	if _, _, err := h.startHunt(ctx, userID); !errors.Is(err, session.ErrUserHasActiveSession) {
		t.Fatalf("expected ErrUserHasActiveSession for duplicate hunt, got %v", err)
	}

	// Verify inventory usage is blocked mid-battle
	invBefore, _ := store.GetInventory(ctx, userID)
	if len(invBefore) == 0 {
		t.Fatal("expected starter potions in inventory")
	}
	if _, err := h.useOrToggleInventoryItem(ctx, userID, invBefore[0].ID); err == nil {
		t.Fatal("expected inventory edit to be blocked during active battle")
	}

	// Cast skill -> attack -> heal -> win & level up
	battle.MonsterExpReward = 150 // guarantee level-up on victory
	_, _, ended, err := h.processBattleTurn(ctx, userID, sess.ID, "skill")
	if err != nil {
		t.Fatalf("skill turn failed: %v", err)
	}

	if !ended {
		// Heal using starter potion
		_, _, ended, err = h.processBattleTurn(ctx, userID, sess.ID, "heal")
		if err != nil {
			t.Fatalf("heal turn failed: %v", err)
		}
	}

	for !ended {
		_, _, ended, err = h.processBattleTurn(ctx, userID, sess.ID, "attack")
		if err != nil {
			t.Fatalf("attack turn failed: %v", err)
		}
	}

	// Session should be cleaned up and player should have leveled up to Lv.2
	if _, active := h.sessions.GetByUser(userID); active {
		t.Fatal("expected battle session to end after victory")
	}
	pAfterHunt, _, _, err := h.loadProfile(ctx, userID)
	if err != nil {
		t.Fatalf("loadProfile failed: %v", err)
	}
	if pAfterHunt.Level < 2 {
		t.Fatalf("expected player to level up to >=2, got Lv.%d (exp=%d)", pAfterHunt.Level, pAfterHunt.Exp)
	}

	// 4. /shop -> buy wooden_sword & cloth_tunic
	if _, err := h.buyShopItem(ctx, userID, "wooden_sword"); err != nil {
		t.Fatalf("buy wooden_sword failed: %v", err)
	}
	if _, err := h.buyShopItem(ctx, userID, "cloth_tunic"); err != nil {
		t.Fatalf("buy cloth_tunic failed: %v", err)
	}

	// 5. /inventory -> equip both items & verify /profile reflects equipment bonuses
	inv, err := store.GetInventory(ctx, userID)
	if err != nil {
		t.Fatalf("GetInventory failed: %v", err)
	}
	for _, item := range inv {
		if item.ItemID == "wooden_sword" || item.ItemID == "cloth_tunic" {
			if _, err := h.useOrToggleInventoryItem(ctx, userID, item.ID); err != nil {
				t.Fatalf("equip %s failed: %v", item.ItemID, err)
			}
		}
	}

	pFinal, stats, equipped, err := h.loadProfile(ctx, userID)
	if err != nil {
		t.Fatalf("final loadProfile failed: %v", err)
	}
	if len(equipped) != 2 {
		t.Fatalf("expected 2 equipped items, got %d", len(equipped))
	}
	if stats.BonusATK != 4 || stats.BonusDEF != 3 || stats.BonusHP != 20 {
		t.Fatalf("unexpected effective stat bonuses: %+v", stats)
	}
	if stats.ATK != pFinal.ATK+4 {
		t.Fatalf("expected effective ATK %d, got %d", pFinal.ATK+4, stats.ATK)
	}
}

func TestBattleConcurrentDoubleClickSafety(t *testing.T) {
	h, _ := newTestRPGHandler(t)
	ctx := context.Background()
	userID := "racer-1"

	if _, _, err := h.createCharacter(ctx, userID, "Racer", model.ClassAssassin); err != nil {
		t.Fatalf("createCharacter failed: %v", err)
	}
	sess, battle, err := h.startHunt(ctx, userID)
	if err != nil {
		t.Fatalf("startHunt failed: %v", err)
	}
	battle.MonsterHP = 25 // will die in 1-2 attacks

	const workers = 10
	var wg sync.WaitGroup
	wg.Add(workers)

	var (
		mu       sync.Mutex
		endCount int
	)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, _, ended, err := h.processBattleTurn(ctx, userID, sess.ID, "attack")
			if err != nil && !errors.Is(err, session.ErrSessionNotFound) {
				t.Errorf("unexpected error during concurrent battle turn: %v", err)
				return
			}
			if ended {
				mu.Lock()
				endCount++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if endCount != 1 {
		t.Fatalf("expected battle to end exactly once across %d concurrent clicks, ended %d times", workers, endCount)
	}
	if _, active := h.sessions.GetByUser(userID); active {
		t.Fatal("expected session to be ended after victory")
	}
}
