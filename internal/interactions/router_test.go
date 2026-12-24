package interactions

import (
	"io"
	"log/slog"
	"reflect"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func makeComponentInteraction(customID string) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionMessageComponent,
			Data: discordgo.MessageComponentInteractionData{
				CustomID: customID,
			},
		},
	}
}

func makeModalInteraction(customID string) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionModalSubmit,
			Data: discordgo.ModalSubmitInteractionData{
				CustomID: customID,
			},
		},
	}
}

func TestRouterComponentRouting(t *testing.T) {
	r := NewRouter(newDiscardLogger())

	var called string
	r.HandleComponent("rpg:profile:refresh", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		called = "exact"
	})
	r.HandleComponentPrefix("rpg:battle:", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		called = "battle_generic"
	})
	r.HandleComponentPrefix("rpg:battle:attack:", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		called = "battle_attack"
	})

	if !r.DispatchComponent(nil, makeComponentInteraction("rpg:profile:refresh")) || called != "exact" {
		t.Fatalf("expected exact handler, got %q", called)
	}

	if !r.DispatchComponent(nil, makeComponentInteraction("rpg:battle:attack:sess42")) || called != "battle_attack" {
		t.Fatalf("expected longest prefix handler battle_attack, got %q", called)
	}

	if !r.DispatchComponent(nil, makeComponentInteraction("rpg:battle:flee:sess42")) || called != "battle_generic" {
		t.Fatalf("expected battle_generic handler, got %q", called)
	}

	if r.DispatchComponent(nil, makeComponentInteraction("unknown:id")) {
		t.Fatalf("expected unhandled custom_id to return false")
	}
}

func TestRouterModalRouting(t *testing.T) {
	r := NewRouter(newDiscardLogger())

	var called string
	r.HandleModal("rpg:create_char", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		called = "modal_exact"
	})
	r.HandleModalPrefix("rpg:shop:buy:", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		called = "modal_shop_buy"
	})

	if !r.DispatchModal(nil, makeModalInteraction("rpg:create_char")) || called != "modal_exact" {
		t.Fatalf("expected modal_exact, got %q", called)
	}

	if !r.DispatchModal(nil, makeModalInteraction("rpg:shop:buy:hp_potion")) || called != "modal_shop_buy" {
		t.Fatalf("expected modal_shop_buy, got %q", called)
	}

	if r.DispatchModal(nil, makeModalInteraction("rpg:other")) {
		t.Fatalf("expected unhandled modal to return false")
	}
}

func TestCustomIDHelpers(t *testing.T) {
	id := BuildCustomID("rpg", "battle", "attack", "abc123")
	if id != "rpg:battle:attack:abc123" {
		t.Fatalf("unexpected custom ID: %q", id)
	}

	parts := ParseCustomID(id)
	want := []string{"rpg", "battle", "attack", "abc123"}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("ParseCustomID() = %v, want %v", parts, want)
	}

	if got := ParseCustomID(""); got != nil {
		t.Fatalf("expected nil for empty custom ID, got %v", got)
	}
}
