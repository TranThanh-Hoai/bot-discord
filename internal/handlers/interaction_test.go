package handlers

import (
	"io"
	"log/slog"
	"testing"

	"bot-discord/internal/interactions"
	"github.com/bwmarrin/discordgo"
)

func TestOnInteractionCreateDispatchesComponentAndModal(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := interactions.NewRouter(log)

	var events []string
	router.HandleComponent("rpg:test:btn", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		events = append(events, "component")
	})
	router.HandleModal("rpg:test:modal", func(_ *discordgo.Session, _ *discordgo.InteractionCreate) {
		events = append(events, "modal")
	})

	handler := OnInteractionCreate(nil, router, log)

	handler(nil, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionMessageComponent,
			Data: discordgo.MessageComponentInteractionData{CustomID: "rpg:test:btn"},
		},
	})
	handler(nil, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionModalSubmit,
			Data: discordgo.ModalSubmitInteractionData{CustomID: "rpg:test:modal"},
		},
	})

	if len(events) != 2 || events[0] != "component" || events[1] != "modal" {
		t.Fatalf("unexpected dispatched events: %v", events)
	}
}
