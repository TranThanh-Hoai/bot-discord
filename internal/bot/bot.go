package bot

import (
	"context"
	"fmt"
	"log/slog"

	"bot-discord/internal/commands"
	"bot-discord/internal/config"
	"bot-discord/internal/handlers"
	"bot-discord/internal/services"
	"github.com/bwmarrin/discordgo"
)

// Bot encapsulates the Discord session, configuration, job service, and command registry.
type Bot struct {
	session    *discordgo.Session
	cfg        *config.Config
	registry   *commands.Registry
	jobService *services.JobSearchService
	log        *slog.Logger
	ctx        context.Context
	cancel     context.CancelFunc
}

// New initializes a Discord Bot instance with configured intents, services, and handlers.
func New(cfg *config.Config, log *slog.Logger) (*Bot, error) {
	session, err := discordgo.New("Bot " + cfg.DiscordToken)
	if err != nil {
		return nil, fmt.Errorf("create discord session: %w", err)
	}

	session.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	jobSvc := services.NewJobSearchService(
		cfg.JobPythonBin,
		cfg.JobScriptPath,
		cfg.JobTimeoutSeconds,
		log,
	)

	registry := commands.NewRegistry(log, jobSvc, cfg)
	session.AddHandler(handlers.OnReady(log))
	session.AddHandler(handlers.OnInteractionCreate(registry, log))

	ctx, cancel := context.WithCancel(context.Background())

	return &Bot{
		session:    session,
		cfg:        cfg,
		registry:   registry,
		jobService: jobSvc,
		log:        log,
		ctx:        ctx,
		cancel:     cancel,
	}, nil
}

// Start opens the Discord gateway connection, registers slash commands, and starts daily reporting.
func (b *Bot) Start() error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("open discord session: %w", err)
	}

	if err := b.registry.RegisterAll(b.session, b.cfg.GuildID); err != nil {
		_ = b.session.Close()
		return err
	}

	b.jobService.StartDailyScheduler(b.ctx, b.session, b.cfg.JobChannelID, b.cfg.JobDailyTimes)
	return nil
}

// Close stops background jobs, cleans up registered commands (in development), and closes Discord.
func (b *Bot) Close() error {
	if b.cancel != nil {
		b.cancel()
	}
	if b.cfg.AppEnv == "development" {
		b.registry.Cleanup(b.session, b.cfg.GuildID)
	}
	return b.session.Close()
}
