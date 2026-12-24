package commands

import (
	"fmt"
	"log/slog"

	"bot-discord/internal/config"
	"bot-discord/internal/services"
	"github.com/bwmarrin/discordgo"
)

// Command pairs a Discord slash command definition with its execution handler.
type Command struct {
	Definition *discordgo.ApplicationCommand
	Execute    func(s *discordgo.Session, i *discordgo.InteractionCreate)
}

// Registry stores and dispatches registered slash commands.
type Registry struct {
	commands   map[string]Command
	registered []*discordgo.ApplicationCommand
	log        *slog.Logger
}

// NewRegistry creates a command registry populated with all bot commands.
func NewRegistry(log *slog.Logger, jobSvc *services.JobSearchService, cfg *config.Config) *Registry {
	r := &Registry{
		commands: make(map[string]Command),
		log:      log,
	}

	r.add(Ping())
	if jobSvc != nil {
		r.add(Scan(jobSvc, log))
		r.add(Jobs(jobSvc, log))
		r.add(Stats(jobSvc, cfg, log))
	}
	return r
}

func (r *Registry) add(cmd Command) {
	r.commands[cmd.Definition.Name] = cmd
}

// Register adds one or more commands to the registry.
func (r *Registry) Register(cmds ...Command) {
	for _, cmd := range cmds {
		r.add(cmd)
	}
}

// RegisterAll registers all commands with Discord for the given guild (or globally if guildID is empty).
func (r *Registry) RegisterAll(s *discordgo.Session, guildID string) error {
	appID := s.State.User.ID
	for _, cmd := range r.commands {
		created, err := s.ApplicationCommandCreate(appID, guildID, cmd.Definition)
		if err != nil {
			return fmt.Errorf("register command %q: %w", cmd.Definition.Name, err)
		}
		r.registered = append(r.registered, created)
		r.log.Info("registered slash command", "command", created.Name, "guild_id", guildID)
	}
	return nil
}

// Dispatch routes an incoming application command interaction to its matching handler.
func (r *Registry) Dispatch(s *discordgo.Session, i *discordgo.InteractionCreate) {
	name := i.ApplicationCommandData().Name
	cmd, ok := r.commands[name]
	if !ok {
		r.log.Warn("unknown slash command", "command", name)
		return
	}
	cmd.Execute(s, i)
}

// Cleanup removes commands that were registered during this session.
func (r *Registry) Cleanup(s *discordgo.Session, guildID string) {
	if s.State == nil || s.State.User == nil {
		return
	}
	appID := s.State.User.ID
	for _, cmd := range r.registered {
		if err := s.ApplicationCommandDelete(appID, guildID, cmd.ID); err != nil {
			r.log.Error("failed to delete command", "command", cmd.Name, "error", err)
		}
	}
}
