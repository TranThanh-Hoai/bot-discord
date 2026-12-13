package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"bot-discord/internal/bot"
	"bot-discord/internal/config"
	"bot-discord/pkg/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	appLog := logger.New(cfg.LogLevel, cfg.AppEnv)

	discordBot, err := bot.New(cfg, appLog)
	if err != nil {
		appLog.Error("failed to initialize bot", "error", err)
		os.Exit(1)
	}

	if err := discordBot.Start(); err != nil {
		appLog.Error("failed to start bot", "error", err)
		os.Exit(1)
	}

	appLog.Info("bot is running; press Ctrl+C to exit")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	appLog.Info("shutting down bot")
	if err := discordBot.Close(); err != nil {
		appLog.Error("error closing bot", "error", err)
		os.Exit(1)
	}
}
