package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	duelGoldReward         int64 = 40
	minDuelTurnsForReward        = 3
	duelPairRewardCooldown       = 10 * time.Minute
)

func (h *RPGHandler) cmdDuel() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "duel",
			Description: "Thách đấu PvP theo lượt với người chơi khác",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "opponent",
					Description: "Người chơi muốn thách đấu",
					Required:    true,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			caller := interactionUser(i)
			if caller == nil {
				return
			}
			var opponent *discordgo.User
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "opponent" {
					opponent = opt.UserValue(s)
				}
			}
			if opponent == nil || opponent.Bot {
				h.respondEphemeral(s, i, "Vui lòng chọn một người chơi hợp lệ để thách đấu.")
				return
			}
			if opponent.ID == caller.ID {
				h.respondEphemeral(s, i, "Bạn không thể tự thách đấu chính mình!")
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			duel, err := h.createDuel(ctx, caller.ID, opponent.ID)
			if err != nil {
				h.respondEphemeral(s, i, "❌ "+err.Error())
				return
			}

			embed, comps := ui.DuelChallengeView(duel.Snapshot())
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) createDuel(ctx context.Context, challengerID, opponentID string) (*engine.DuelState, error) {
	p1, s1, _, err := h.loadProfile(ctx, challengerID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, errors.New("Bạn chưa có nhân vật! Dùng `/start` trước.")
	}
	if err != nil {
		return nil, err
	}
	p2, s2, _, err := h.loadProfile(ctx, opponentID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, errors.New("Đối thủ chưa tạo nhân vật RPG!")
	}
	if err != nil {
		return nil, err
	}

	duel := engine.NewDuelState(p1, s1, p2, s2)
	h.socialMu.Lock()
	h.duels[duel.ID] = duel
	h.socialMu.Unlock()
	return duel, nil
}

func (h *RPGHandler) handleDuelInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:duel:<action>:<duelID>
	if len(parts) != 4 {
		h.respondEphemeral(s, i, "Thao tác PvP không hợp lệ.")
		return
	}
	action := parts[2]
	duelID := parts[3]

	h.socialMu.RLock()
	duel, ok := h.duels[duelID]
	h.socialMu.RUnlock()
	if !ok || duel.IsExpired(h.now(), socialSessionTTL) {
		h.socialMu.Lock()
		delete(h.duels, duelID)
		h.socialMu.Unlock()
		h.respondEphemeral(s, i, "⌛ Lời thách đấu này đã hết hạn hoặc kết thúc.")
		return
	}

	switch action {
	case "accept":
		if user.ID != duel.Opponent.UserID {
			h.respondEphemeral(s, i, "Chỉ người bị thách đấu mới có thể bấm Chấp nhận!")
			return
		}
		duel.Accept()
		embed, comps := ui.DuelActiveView(duel.Snapshot(), "", false)
		h.updateMessage(s, i, embed, comps)
	case "decline":
		if user.ID != duel.Opponent.UserID && user.ID != duel.Challenger.UserID {
			h.respondEphemeral(s, i, "Bạn không phải người trong trận đấu này.")
			return
		}
		duel.Decline()
		h.socialMu.Lock()
		delete(h.duels, duelID)
		h.socialMu.Unlock()
		embed, comps := ui.DuelActiveView(duel.Snapshot(), "", true)
		h.updateMessage(s, i, embed, comps)
	case "attack", "skill", "useskill", "forfeit":
		skillID := ""
		if action == "useskill" && len(i.MessageComponentData().Values) > 0 {
			skillID = i.MessageComponentData().Values[0]
		}
		finished, err := duel.ExecuteTurn(user.ID, action, skillID, h.rng)
		if err != nil {
			switch {
			case errors.Is(err, engine.ErrInsufficientMP):
				h.respondEphemeral(s, i, "💙 Bạn không đủ MP để tung kỹ năng!")
			case errors.Is(err, engine.ErrSkillOnCooldown):
				h.respondEphemeral(s, i, "⏳ Kỹ năng đang hồi chiêu! Hãy chọn kỹ năng khác hoặc đánh thường.")
			case errors.Is(err, engine.ErrSkillLocked):
				h.respondEphemeral(s, i, "🔒 Kỹ năng này chưa mở khóa hoặc không thuộc nhánh nghề của bạn!")
			default:
				h.respondEphemeral(s, i, "⚠️ "+err.Error())
			}
			return
		}
		outcomeNote := ""
		if finished {
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()
			outcomeNote = h.finalizeDuelOutcome(ctx, duel.Snapshot())

			h.socialMu.Lock()
			delete(h.duels, duelID)
			h.socialMu.Unlock()
		}
		embed, comps := ui.DuelActiveView(duel.Snapshot(), outcomeNote, finished)
		h.updateMessage(s, i, embed, comps)
	}
}

func duelPairCooldownKey(idA, idB string) string {
	if idA > idB {
		idA, idB = idB, idA
	}
	return "duelpair:" + idA + ":" + idB
}

func (h *RPGHandler) finalizeDuelOutcome(ctx context.Context, snap engine.DuelSnapshot) string {
	winnerName := snap.Challenger.Name
	if snap.WinnerID == snap.Opponent.UserID {
		winnerName = snap.Opponent.Name
	}

	if snap.Forfeited && snap.Turn < minDuelTurnsForReward {
		return fmt.Sprintf("🏳️ **%s** chiến thắng do đối thủ đầu hàng sớm (chưa đủ %d lượt → không tính thưởng Vàng/thành tích PvP).", winnerName, minDuelTurnsForReward)
	}

	pairKey := duelPairCooldownKey(snap.WinnerID, snap.LoserID)
	rem, acquired, err := h.store.TryAcquireCooldown(ctx, pairKey, "duel_reward", duelPairRewardCooldown, h.now())
	if err != nil {
		h.log.Error("duel: check reward cooldown failed", "error", err)
		return fmt.Sprintf("🏆 **%s** giành chiến thắng!", winnerName)
	}
	if !acquired {
		return fmt.Sprintf("🏆 **%s** giành chiến thắng! *(Trận giao hữu — chờ **%s** để nhận thưởng lại với đối thủ này)*", winnerName, formatRemainingDuration(rem))
	}

	if err := h.store.RecordDuelResult(ctx, snap.WinnerID, snap.LoserID, duelGoldReward); err != nil {
		h.log.Error("duel: record result failed", "error", err)
	}
	h.recordQuestEvent(ctx, snap.WinnerID, model.QuestEventDuelPlay, 1)
	h.recordQuestEvent(ctx, snap.LoserID, model.QuestEventDuelPlay, 1)
	achNotes := h.recordAchievementEventNotes(ctx, snap.WinnerID, model.AchEventDuelWin, 1, false)
	if w, err := h.store.GetPlayer(ctx, snap.WinnerID); err == nil {
		achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, snap.WinnerID, model.AchEventGold, int(w.Gold), true)...)
	}

	msg := fmt.Sprintf("🏆 **%s** giành chiến thắng và nhận **+%d Vàng** danh dự!", winnerName, duelGoldReward)
	if len(achNotes) > 0 {
		msg += "\n" + strings.Join(achNotes, "\n")
	}
	return msg
}
