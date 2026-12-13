package handlers

import (
	"log/slog"

	"bot-discord/internal/commands"
	"github.com/bwmarrin/discordgo"
)

// OnInteractionCreate routes Discord interactions to the appropriate handler.
func OnInteractionCreate(registry *commands.Registry, log *slog.Logger) func(s *discordgo.Session, i *discordgo.InteractionCreate) {
	return func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if i.Type != discordgo.InteractionApplicationCommand {
			log.Debug("ignoring non-command interaction", "type", i.Type)
			return
		}
		registry.Dispatch(s, i)
	}
}
