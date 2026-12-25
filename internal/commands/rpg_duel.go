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

const duelGoldReward int64 = 40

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
	case "attack", "skill", "forfeit":
		finished, err := duel.ExecuteTurn(user.ID, action, "", h.rng)
		if err != nil {
			h.respondEphemeral(s, i, "⚠️ "+err.Error())
			return
		}
		outcomeNote := ""
		if finished {
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()
			snap := duel.Snapshot()
			if err := h.store.RecordDuelResult(ctx, snap.WinnerID, snap.LoserID, duelGoldReward); err != nil {
				h.log.Error("duel: record result failed", "error", err)
			}
			h.recordQuestEvent(ctx, snap.WinnerID, model.QuestEventDuelPlay, 1)
			h.recordQuestEvent(ctx, snap.LoserID, model.QuestEventDuelPlay, 1)
			h.recordAchievementEvent(ctx, snap.WinnerID, model.AchEventDuelWin, 1, false)

			winnerName := snap.Challenger.Name
			if snap.WinnerID == snap.Opponent.UserID {
				winnerName = snap.Opponent.Name
			}
			outcomeNote = fmt.Sprintf("🏆 **%s** giành chiến thắng và nhận **+%d Vàng** danh dự!", winnerName, duelGoldReward)

			h.socialMu.Lock()
			delete(h.duels, duelID)
			h.socialMu.Unlock()
		}
		embed, comps := ui.DuelActiveView(duel.Snapshot(), outcomeNote, finished)
		h.updateMessage(s, i, embed, comps)
	}
}
