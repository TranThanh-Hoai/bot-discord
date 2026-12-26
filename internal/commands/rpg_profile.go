package commands

import (
	"context"
	"errors"

	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdProfile() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "profile",
			Description: "Xem hồ sơ nhân vật, chỉ số và trang bị đang mặc",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Người chơi muốn xem hồ sơ (bỏ trống để xem của bạn)",
					Required:    false,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			caller := interactionUser(i)
			if caller == nil {
				return
			}

			targetID := caller.ID
			isSelf := true
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "user" {
					if u := opt.UserValue(s); u != nil {
						targetID = u.ID
						isSelf = u.ID == caller.ID
					}
				}
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			player, stats, equipped, err := h.loadProfile(ctx, targetID)
			if errors.Is(err, storage.ErrNotFound) {
				if isSelf {
					h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` để bắt đầu hành trình.")
				} else {
					h.respondEphemeral(s, i, "Người chơi này chưa tạo nhân vật RPG.")
				}
				return
			}
			if err != nil {
				h.log.Error("profile: load failed", "target_id", targetID, "error", err)
				h.respondEphemeral(s, i, "Không thể tải hồ sơ nhân vật. Vui lòng thử lại sau.")
				return
			}

			var activePet *storage.PlayerPet
			if pet, pErr := h.store.GetActivePet(ctx, targetID); pErr == nil {
				activePet = pet
			}
			h.respondEmbed(s, i, ui.ProfileEmbedWithPet(player, stats, equipped, activePet), nil)
		},
	}
}

func (h *RPGHandler) loadProfile(
	ctx context.Context,
	userID string,
) (*storage.Player, model.EffectiveStats, []storage.InventoryItem, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, model.EffectiveStats{}, nil, err
	}
	if regen := engine.RegenerateStamina(player, h.now()); regen > 0 {
		_ = h.store.UpdatePlayer(ctx, player)
	}
	stats, equipped, _, err := h.computeFullEffectiveStats(ctx, player)
	if err != nil {
		return nil, model.EffectiveStats{}, nil, err
	}
	return player, stats, equipped, nil
}

func (h *RPGHandler) computeFullEffectiveStats(
	ctx context.Context,
	player *storage.Player,
) (model.EffectiveStats, []storage.InventoryItem, int, error) {
	equipped, err := h.store.GetEquippedItems(ctx, player.UserID)
	if err != nil {
		return model.EffectiveStats{}, nil, 0, err
	}
	stats := engine.ComputeEffectiveStats(player, equipped)
	if pet, pErr := h.store.GetActivePet(ctx, player.UserID); pErr == nil && pet != nil {
		stats = engine.ApplyPetBuff(stats, pet.PetID, pet.Level)
	}
	guildLevel := 0
	if g, gErr := h.store.GetPlayerGuild(ctx, player.UserID); gErr == nil && g != nil {
		guildLevel = g.Level
		stats = engine.ApplyGuildBuff(stats, g.Level)
	}
	return stats, equipped, guildLevel, nil
}
