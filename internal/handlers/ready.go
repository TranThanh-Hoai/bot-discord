package handlers

import (
	"log/slog"

	"github.com/bwmarrin/discordgo"
)

// OnReady logs when the Discord gateway session is ready.
func OnReady(log *slog.Logger) func(s *discordgo.Session, r *discordgo.Ready) {
	return func(s *discordgo.Session, r *discordgo.Ready) {
		log.Info("bot is connected and ready",
			"username", r.User.Username,
			"user_id", r.User.ID,
			"guilds", len(r.Guilds),
		)
	}
}
