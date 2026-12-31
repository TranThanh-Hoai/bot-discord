package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"bot-discord/internal/commands"
	"bot-discord/internal/config"
	"bot-discord/internal/handlers"
	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/services"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

// Bot encapsulates the Discord session, configuration, RPG & Job Search infrastructure, and command registry.
type Bot struct {
	session           *discordgo.Session
	cfg               *config.Config
	registry          *commands.Registry
	interactionRouter *interactions.Router
	rpgHandler        *commands.RPGHandler
	jobHandler        *commands.JobHandler
	store             *storage.Store
	jobStore          *storage.JobStore
	cooldowns         *cooldown.Manager
	sessions          *session.Manager
	jobService        *services.JobSearchService
	log               *slog.Logger
	ctx               context.Context
	cancel            context.CancelFunc
}

// New initializes a Discord Bot instance with configured intents, RPG & Job Search core services, and handlers.
func New(cfg *config.Config, log *slog.Logger) (*Bot, error) {
	store, err := storage.NewSQLite(cfg.RPGDBPath, log)
	if err != nil {
		return nil, fmt.Errorf("init sqlite storage: %w", err)
	}

	jobDBPath := cfg.JobDBPath
	if jobDBPath == "" {
		jobDBPath = "data/jobs.db"
	}
	jobStore, err := storage.NewJobStore(jobDBPath, log)
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("init job sqlite storage: %w", err)
	}

	dgSession, err := discordgo.New("Bot " + cfg.DiscordToken)
	if err != nil {
		_ = jobStore.Close()
		_ = store.Close()
		return nil, fmt.Errorf("create discord session: %w", err)
	}

	dgSession.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	jobSvc := services.NewJobSearchService(
		cfg.JobPythonBin,
		cfg.JobScriptPath,
		cfg.JobTimeoutSeconds,
		log,
	)
	jobSvc.AttachStore(jobStore)

	registry := commands.NewRegistry(log, jobSvc, cfg)
	router := interactions.NewRouter(log)
	cooldownMgr := cooldown.NewManager()
	sessionMgr := session.NewManager()

	rpgHandler := commands.NewRPGHandler(store, cooldownMgr, sessionMgr, log)
	registry.Register(rpgHandler.Commands()...)
	rpgHandler.RegisterInteractions(router)

	jobHandler := commands.NewJobHandler(jobSvc, jobStore, cooldownMgr, cfg, log)
	registry.Register(jobHandler.Commands()...)
	jobHandler.RegisterInteractions(router)

	dgSession.AddHandler(handlers.OnReady(log))
	dgSession.AddHandler(handlers.OnInteractionCreate(registry, router, log))

	ctx, cancel := context.WithCancel(context.Background())

	return &Bot{
		session:           dgSession,
		cfg:               cfg,
		registry:          registry,
		interactionRouter: router,
		rpgHandler:        rpgHandler,
		jobHandler:        jobHandler,
		store:             store,
		jobStore:          jobStore,
		cooldowns:         cooldownMgr,
		sessions:          sessionMgr,
		jobService:        jobSvc,
		log:               log,
		ctx:               ctx,
		cancel:            cancel,
	}, nil
}

// Start opens the Discord gateway connection, registers slash commands, and starts background workers.
func (b *Bot) Start() error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("open discord session: %w", err)
	}

	if err := b.registry.RegisterAll(b.session, b.cfg.GuildID); err != nil {
		_ = b.session.Close()
		return err
	}

	b.cooldowns.StartCleanupLoop(b.ctx, time.Minute)
	b.sessions.StartCleanupLoop(b.ctx, time.Minute)
	b.rpgHandler.StartSocialCleanupLoop(b.ctx, time.Minute)
	b.rpgHandler.StartWorldBossScheduler(b.ctx, b.session, b.cfg.RPGBossChannelID, b.cfg.RPGBossInterval)
	b.jobService.StartDailyScheduler(b.ctx, b.session, b.cfg.JobChannelID, b.cfg.JobDailyTimes)
	return nil
}

// Close stops background jobs, cleans up registered commands (in development), closes Discord and storage.
func (b *Bot) Close() error {
	if b.cancel != nil {
		b.cancel()
	}
	if b.cfg.AppEnv == "development" {
		b.registry.Cleanup(b.session, b.cfg.GuildID)
	}

	var errs []error
	if err := b.session.Close(); err != nil {
		errs = append(errs, fmt.Errorf("close discord session: %w", err))
	}
	if b.jobStore != nil {
		if err := b.jobStore.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close job sqlite storage: %w", err))
		}
	}
	if b.store != nil {
		if err := b.store.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close sqlite storage: %w", err))
		}
	}
	return errors.Join(errs...)
}
