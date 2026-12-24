package handlers

import (
	"log/slog"

	"bot-discord/internal/commands"
	"bot-discord/internal/interactions"
	"github.com/bwmarrin/discordgo"
)

// OnInteractionCreate routes Discord interactions (slash commands, components, and modals)
// to the appropriate registry or router.
func OnInteractionCreate(
	registry *commands.Registry,
	router *interactions.Router,
	log *slog.Logger,
) func(s *discordgo.Session, i *discordgo.InteractionCreate) {
	return func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		switch i.Type {
		case discordgo.InteractionApplicationCommand:
			if registry != nil {
				registry.Dispatch(s, i)
			}
		case discordgo.InteractionMessageComponent:
			if router != nil {
				router.DispatchComponent(s, i)
			}
		case discordgo.InteractionModalSubmit:
			if router != nil {
				router.DispatchModal(s, i)
			}
		default:
			log.Debug("ignoring unsupported interaction type", "type", i.Type)
		}
	}
}
