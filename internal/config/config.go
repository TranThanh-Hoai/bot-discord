package config

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	DiscordToken           string
	GuildID                string
	AppEnv                 string
	LogLevel               string
	RPGDBPath              string
	RPGBossChannelID       string
	RPGBossInterval        int
	JobDBPath              string
	JobChannelID           string
	JobDailyTimes          []string
	JobPythonBin           string
	JobScriptPath          string
	JobTimeoutSeconds      int
	JobScanCooldownSeconds int
}

// Load reads configuration from .env (if present) and environment variables, then validates required fields.
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load .env file: %w", err)
	}

	timeoutSec := 180
	if raw := strings.TrimSpace(os.Getenv("JOB_TIMEOUT_SECONDS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return nil, fmt.Errorf("invalid JOB_TIMEOUT_SECONDS %q", raw)
		}
		timeoutSec = parsed
	}

	scanCooldownSec := 180
	if raw := strings.TrimSpace(os.Getenv("JOB_SCAN_COOLDOWN_SECONDS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			scanCooldownSec = parsed
		}
	}

	dailyTimes := parseDailyTimes(getEnvOrDefault("JOB_DAILY_TIMES", "08:30"))
	pythonBin := strings.TrimSpace(os.Getenv("JOB_PYTHON_BIN"))
	if pythonBin == "" {
		pythonBin = detectPythonBin()
	}

	bossIntervalMin := 180
	if raw := strings.TrimSpace(os.Getenv("RPG_BOSS_INTERVAL_MINUTES")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			bossIntervalMin = parsed
		}
	}

	jobDBPath := strings.TrimSpace(os.Getenv("JOB_DB_PATH"))
	if jobDBPath == "" {
		jobDBPath = strings.TrimSpace(os.Getenv("BOT_DB_PATH"))
	}
	if jobDBPath == "" {
		jobDBPath = "data/jobs.db"
	}

	cfg := &Config{
		DiscordToken:           os.Getenv("DISCORD_TOKEN"),
		GuildID:                os.Getenv("DISCORD_GUILD_ID"),
		AppEnv:                 getEnvOrDefault("APP_ENV", "development"),
		LogLevel:               getEnvOrDefault("LOG_LEVEL", "info"),
		RPGDBPath:              getEnvOrDefault("RPG_DB_PATH", "data/rpg.db"),
		RPGBossChannelID:       strings.TrimSpace(os.Getenv("RPG_BOSS_CHANNEL_ID")),
		RPGBossInterval:        bossIntervalMin,
		JobDBPath:              jobDBPath,
		JobChannelID:           strings.TrimSpace(os.Getenv("DISCORD_JOB_CHANNEL_ID")),
		JobDailyTimes:          dailyTimes,
		JobPythonBin:           pythonBin,
		JobScriptPath:          getEnvOrDefault("JOB_SCRIPT_PATH", "scripts/job_search/search.py"),
		JobTimeoutSeconds:      timeoutSec,
		JobScanCooldownSeconds: scanCooldownSec,
	}

	if cfg.DiscordToken == "" {
		return nil, errors.New("DISCORD_TOKEN environment variable is required")
	}

	return cfg, nil
}

func parseDailyTimes(raw string) []string {
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func detectPythonBin() string {
	for _, candidate := range []string{"py", "python", "python3"} {
		if _, err := exec.LookPath(candidate); err == nil {
			return candidate
		}
	}
	return "python"
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
