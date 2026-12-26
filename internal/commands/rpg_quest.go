package commands

import (
	"context"
	"errors"
	"fmt"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdQuest() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "quest",
			Description: "Xem và nhận thưởng nhiệm vụ ngày/tuần",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderQuestsView(ctx, user.ID, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				return
			}
			if err != nil {
				h.log.Error("quest: render failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể mở bảng nhiệm vụ.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleQuestInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:quest:claim:<userID>
	if len(parts) < 4 || parts[3] != user.ID {
		h.respondEphemeral(s, i, "Bảng nhiệm vụ này thuộc về người chơi khác! Dùng `/quest` để mở của bạn.")
		return
	}
	if len(data.Values) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	notice, err := h.claimQuest(ctx, user.ID, data.Values[0])
	if err != nil {
		notice = "❌ " + err.Error()
	}

	embed, comps, err := h.renderQuestsView(ctx, user.ID, notice)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể cập nhật bảng nhiệm vụ.")
		return
	}
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) renderQuestsView(ctx context.Context, userID, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	now := h.now().UTC()
	progressMap, err := h.store.GetPlayerQuests(ctx, userID, engine.DailyPeriodKey(now), engine.WeeklyPeriodKey(now))
	if err != nil {
		return nil, nil, err
	}
	embed, comps := ui.QuestsView(userID, player, progressMap, notice)
	return embed, comps, nil
}

func (h *RPGHandler) claimQuest(ctx context.Context, userID, questID string) (string, error) {
	q, ok := model.GetQuest(questID)
	if !ok {
		return "", errors.New("Nhiệm vụ không tồn tại.")
	}
	now := h.now().UTC()
	periodKey := engine.DailyPeriodKey(now)
	if q.Period == model.QuestWeekly {
		periodKey = engine.WeeklyPeriodKey(now)
	}

	var itemRarity string
	var stackable bool
	if q.RewardItemID != "" {
		if def, exists := model.GetItem(q.RewardItemID); exists {
			itemRarity = string(def.Rarity)
			stackable = def.Stackable
		}
	}

	err := h.store.ClaimQuestReward(ctx, userID, q.ID, periodKey, q.RewardGold, q.RewardItemID, q.RewardItemQty, stackable, itemRarity)
	if errors.Is(err, storage.ErrQuestAlreadyClaimed) {
		return "", errors.New("Bạn đã nhận thưởng nhiệm vụ này rồi.")
	}
	if errors.Is(err, storage.ErrQuestNotCompleted) {
		return "", errors.New("Nhiệm vụ chưa hoàn thành.")
	}
	if err != nil {
		return "", fmt.Errorf("không thể nhận thưởng: %w", err)
	}

	msg := fmt.Sprintf("🎉 Đã nhận thưởng **%s**: **+%d Vàng**", q.Title, q.RewardGold)
	if q.RewardItemID != "" && q.RewardItemQty > 0 {
		if def, exists := model.GetItem(q.RewardItemID); exists {
			msg += fmt.Sprintf(" + %s **%s** x%d", def.Emoji, def.Name, q.RewardItemQty)
		}
	}
	if p, pErr := h.store.GetPlayer(ctx, userID); pErr == nil {
		for _, achNote := range h.recordAchievementEventNotes(ctx, userID, model.AchEventGold, int(p.Gold), true) {
			msg += "\n" + achNote
		}
	}
	return msg, nil
}

func (h *RPGHandler) recordQuestEvent(ctx context.Context, userID string, event model.QuestEvent, delta int) {
	now := h.now().UTC()
	for _, q := range model.QuestsForEvent(event) {
		periodKey := engine.DailyPeriodKey(now)
		if q.Period == model.QuestWeekly {
			periodKey = engine.WeeklyPeriodKey(now)
		}
		if err := h.store.IncrementQuestProgress(ctx, userID, q.ID, string(q.Period), periodKey, q.Target, delta); err != nil {
			h.log.Warn("quest: failed to increment progress", "user_id", userID, "quest_id", q.ID, "error", err)
		}
	}
}
