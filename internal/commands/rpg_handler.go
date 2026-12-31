package commands

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	rpgRequestTimeout = 10 * time.Second
	battleSessionTTL  = 5 * time.Minute
	socialSessionTTL  = 10 * time.Minute
	huntCooldown      = 5 * time.Second
	shopCooldown      = 1 * time.Second
	dailyCooldown     = 3 * time.Second
)

// RPGHandler coordinates all RPG slash commands and component/modal interactions.
type RPGHandler struct {
	store       *storage.Store
	cooldowns   *cooldown.Manager
	sessions    *session.Manager
	log         *slog.Logger
	rng         engine.RNG
	now         func() time.Time
	socialMu        sync.RWMutex
	duels           map[string]*engine.DuelState
	trades          map[string]*engine.TradeState
	worldBoss       *engine.WorldBossState
	nextWorldBossAt time.Time
	guildBosses     map[int64]*engine.WorldBossState
}

// NewRPGHandler constructs a new RPGHandler with injected dependencies.
func NewRPGHandler(
	store *storage.Store,
	cooldowns *cooldown.Manager,
	sessions *session.Manager,
	log *slog.Logger,
) *RPGHandler {
	if log == nil {
		log = slog.Default()
	}
	if store != nil {
		store.SetStackableChecker(func(itemID string) bool {
			def, ok := model.GetItem(itemID)
			return ok && def.Stackable
		})
	}
	return &RPGHandler{
		store:       store,
		cooldowns:   cooldowns,
		sessions:    sessions,
		log:         log,
		rng:         engine.DefaultRNG(),
		now:         time.Now,
		duels:       make(map[string]*engine.DuelState),
		trades:      make(map[string]*engine.TradeState),
		guildBosses: make(map[int64]*engine.WorldBossState),
	}
}

// Commands returns all RPG slash commands for registration in Registry.
func (h *RPGHandler) Commands() []Command {
	return []Command{
		h.cmdHelp(),
		h.cmdStart(),
		h.cmdProfile(),
		h.cmdHunt(),
		h.cmdInventory(),
		h.cmdShop(),
		h.cmdDaily(),
		h.cmdUpgrade(),
		h.cmdCraft(),
		h.cmdReforge(),
		h.cmdAdvance(),
		h.cmdDungeon(),
		h.cmdQuest(),
		h.cmdDuel(),
		h.cmdBoss(),
		h.cmdTrade(),
		h.cmdMarket(),
		h.cmdLeaderboard(),
		h.cmdGuild(),
		h.cmdAchievement(),
		h.cmdPet(),
	}
}

// StartSocialCleanupLoop periodically evicts expired duels, trades, and finished guild bosses from RAM.
func (h *RPGHandler) StartSocialCleanupLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.cleanupExpiredSocial(h.now())
			}
		}
	}()
}

func (h *RPGHandler) cleanupExpiredSocial(now time.Time) {
	h.socialMu.Lock()
	for id, d := range h.duels {
		if d.IsExpired(now, socialSessionTTL) {
			delete(h.duels, id)
		}
	}
	for id, t := range h.trades {
		if t.IsExpired(now, socialSessionTTL) {
			delete(h.trades, id)
		}
	}
	for gid, b := range h.guildBosses {
		snap := b.Snapshot()
		if !snap.Active || now.UTC().After(snap.ExpiresAt) {
			delete(h.guildBosses, gid)
		}
	}
	h.socialMu.Unlock()

	if h.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if refunded, err := h.store.ExpireMarketListingsTx(ctx, now); err != nil {
			h.log.Error("market expiry cleanup failed", "error", err)
		} else if refunded > 0 {
			h.log.Info("refunded expired market listings", "count", refunded)
		}
		if _, err := h.store.CleanupExpiredCooldowns(ctx, now); err != nil {
			h.log.Error("persistent cooldown cleanup failed", "error", err)
		}
	}
}

// RegisterInteractions binds all RPG component and modal prefixes to the interaction router.
func (h *RPGHandler) RegisterInteractions(router *interactions.Router) {
	if router == nil {
		return
	}
	router.HandleComponentPrefix("rpg:start:class:", h.handleStartClassSelect)
	router.HandleModalPrefix("rpg:start:modal:", h.handleStartModalSubmit)
	router.HandleComponentPrefix("rpg:battle:", h.handleBattleAction)
	router.HandleComponentPrefix("rpg:inv:", h.handleInventoryInteraction)
	router.HandleComponentPrefix("rpg:shop:", h.handleShopInteraction)
	router.HandleComponentPrefix("rpg:upgrade:", h.handleUpgradeInteraction)
	router.HandleComponentPrefix("rpg:dungeon:", h.handleDungeonInteraction)
	router.HandleComponentPrefix("rpg:quest:", h.handleQuestInteraction)
	router.HandleComponentPrefix("rpg:duel:", h.handleDuelInteraction)
	router.HandleComponentPrefix("rpg:boss:", h.handleBossInteraction)
	router.HandleComponentPrefix("rpg:guildboss:", h.handleGuildBossInteraction)
	router.HandleComponentPrefix("rpg:trade:", h.handleTradeInteraction)
	router.HandleModalPrefix("rpg:trade:goldmodal:", h.handleTradeGoldModal)
	router.HandleComponentPrefix("rpg:leaderboard:", h.handleLeaderboardInteraction)
	router.HandleComponentPrefix("rpg:craft:", h.handleCraftInteraction)
	router.HandleComponentPrefix("rpg:reforge:", h.handleReforgeInteraction)
	router.HandleComponentPrefix("rpg:advance:", h.handleAdvanceInteraction)
	router.HandleComponentPrefix("rpg:market:", h.handleMarketInteraction)
	router.HandleComponentPrefix("rpg:ach:", h.handleAchievementInteraction)
	router.HandleComponentPrefix("rpg:pet:", h.handlePetInteraction)
	router.HandleComponent("rpg:help:tab", h.handleHelpInteraction)
}

func interactionUser(i *discordgo.InteractionCreate) *discordgo.User {
	if i == nil {
		return nil
	}
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User
	}
	return i.User
}

func (h *RPGHandler) respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, msg string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: msg,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		h.log.Error("failed to send ephemeral response", "error", err)
	}
}

func (h *RPGHandler) respondEmbed(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	embed *discordgo.MessageEmbed,
	components []discordgo.MessageComponent,
) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	}); err != nil {
		h.log.Error("failed to send embed response", "error", err)
	}
}

func (h *RPGHandler) updateMessage(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	embed *discordgo.MessageEmbed,
	components []discordgo.MessageComponent,
) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	}); err != nil {
		h.log.Error("failed to update interaction message", "error", err)
	}
}

func formatRemainingDuration(d time.Duration) string {
	if d < time.Second {
		return "1 giây"
	}
	totalSec := int(d.Round(time.Second).Seconds())
	hours := totalSec / 3600
	minutes := (totalSec % 3600) / 60
	seconds := totalSec % 60
	switch {
	case hours > 0:
		return fmt.Sprintf("%d giờ %d phút", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%d phút %d giây", minutes, seconds)
	default:
		return fmt.Sprintf("%d giây", seconds)
	}
}
