package commands

import (
	"context"
	"errors"
	"fmt"

	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdDaily() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "daily",
			Description: "Điểm danh hàng ngày để nhận Vàng, Stamina và tích lũy streak",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}

			if rem, ok := h.cooldowns.TryAcquire(user.ID, "daily", dailyCooldown); !ok {
				h.respondEphemeral(s, i, fmt.Sprintf("⏳ Vui lòng chờ %s.", formatRemainingDuration(rem)))
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			player, eval, achNotes, err := h.claimDailyWithNotes(ctx, user.ID)
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				return
			}
			if err != nil {
				h.log.Error("daily: claim failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể điểm danh lúc này. Vui lòng thử lại sau.")
				return
			}

			if !eval.Eligible {
				wait := eval.NextResetAt.Sub(h.now().UTC())
				h.respondEphemeral(
					s, i,
					fmt.Sprintf(
						"📅 Bạn đã điểm danh hôm nay rồi! (Streak hiện tại: **%d ngày** 🔥)\nQuay lại sau **%s** (00:00 UTC).",
						eval.NewStreak, formatRemainingDuration(wait),
					),
				)
				return
			}

			embed := ui.DailyEmbed(player, eval)
			if len(achNotes) > 0 {
				msg := embed.Description
				for _, n := range achNotes {
					msg += "\n" + n
				}
				embed.Description = msg
			}
			h.respondEmbed(s, i, embed, nil)
		},
	}
}

func (h *RPGHandler) claimDaily(ctx context.Context, userID string) (*storage.Player, engine.DailyEvaluation, error) {
	p, eval, _, err := h.claimDailyWithNotes(ctx, userID)
	return p, eval, err
}

func (h *RPGHandler) claimDailyWithNotes(ctx context.Context, userID string) (*storage.Player, engine.DailyEvaluation, []string, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, engine.DailyEvaluation{}, nil, err
	}

	now := h.now().UTC()
	eval := engine.EvaluateDaily(player, now)
	if !eval.Eligible {
		return player, eval, nil, nil
	}

	engine.RegenerateStamina(player, now)
	player.DailyStreak = eval.NewStreak
	player.LastDailyAt = &now
	player.Gold += eval.Gold
	player.Stamina = min(player.MaxStamina, player.Stamina+eval.Stamina)

	if err := h.store.UpdatePlayer(ctx, player); err != nil {
		return nil, engine.DailyEvaluation{}, nil, err
	}

	achNotes := h.recordAchievementEventNotes(ctx, userID, model.AchEventGold, int(player.Gold), true)
	return player, eval, achNotes, nil
}
