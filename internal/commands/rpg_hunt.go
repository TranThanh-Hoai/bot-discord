package commands

import (
	"context"
	"errors"
	"fmt"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

var (
	errNotEnoughStamina = errors.New("not enough stamina")
	errNoHealingPotion  = errors.New("no healing potion in inventory")
	errNotSessionOwner  = errors.New("not session owner")
)

func (h *RPGHandler) cmdHunt() Command {
	zones := model.AllZones()
	choices := make([]*discordgo.ApplicationCommandOptionChoice, 0, len(zones))
	for _, z := range zones {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: z, Value: z})
	}
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "hunt",
			Description: "Đi săn quái ngẫu nhiên và chiến đấu theo lượt bằng Button",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "zone",
					Description: "Chọn khu vực săn quái (bỏ trống để tự chọn theo cấp)",
					Required:    false,
					Choices:     choices,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}

			if rem, ok := h.cooldowns.TryAcquire(user.ID, "hunt", huntCooldown); !ok {
				h.respondEphemeral(s, i, fmt.Sprintf("⏳ Vui lòng chờ **%s** trước khi đi săn tiếp.", formatRemainingDuration(rem)))
				return
			}

			zone := ""
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "zone" {
					zone = opt.StringValue()
				}
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			sess, battle, err := h.startHuntInZone(ctx, user.ID, zone)
			if err != nil {
				switch {
				case errors.Is(err, storage.ErrNotFound):
					h.cooldowns.Reset(user.ID, "hunt")
					h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				case errors.Is(err, session.ErrUserHasActiveSession):
					h.cooldowns.Reset(user.ID, "hunt")
					h.respondEphemeral(s, i, "⚔️ Bạn đang có một trận chiến đang diễn ra! Hãy hoàn thành trận hiện tại trước.")
				case errors.Is(err, errNotEnoughStamina):
					h.cooldowns.Reset(user.ID, "hunt")
					h.respondEphemeral(s, i, fmt.Sprintf("⚡ Không đủ Stamina! Cần **%d Stamina** mỗi lần đi săn. Hãy dùng `/daily` hoặc mua **🍞 Bánh Mì Hành Quân** ở `/shop`.", engine.HuntStaminaCost))
				default:
					h.cooldowns.Reset(user.ID, "hunt")
					h.log.Error("hunt: failed to start", "user_id", user.ID, "error", err)
					h.respondEphemeral(s, i, "Không thể bắt đầu trận chiến. Vui lòng thử lại sau.")
				}
				return
			}

			embed, comps := ui.BattleView(sess.ID, battle, "", false)
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) startHunt(ctx context.Context, userID string) (*session.Session, *engine.BattleState, error) {
	return h.startHuntInZone(ctx, userID, "")
}

func (h *RPGHandler) startHuntInZone(ctx context.Context, userID, zone string) (*session.Session, *engine.BattleState, error) {
	player, stats, _, err := h.loadProfile(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if player.Stamina < engine.HuntStaminaCost {
		return nil, nil, errNotEnoughStamina
	}

	battle := engine.NewBattleInZone(player, stats, zone, h.rng)
	sess, err := h.sessions.Create(userID, "battle", battleSessionTTL, battle)
	if err != nil {
		return nil, nil, err
	}

	player.Stamina -= engine.HuntStaminaCost
	player.HP = battle.PlayerHP
	player.MP = battle.PlayerMP
	if err := h.store.UpdatePlayer(ctx, player); err != nil {
		h.sessions.End(sess.ID)
		return nil, nil, err
	}

	return sess, battle, nil
}

func (h *RPGHandler) handleBattleAction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:battle:<action>:<sessionID>
	if len(parts) != 4 {
		h.respondEphemeral(s, i, "Thao tác chiến đấu không hợp lệ.")
		return
	}
	action := parts[2]
	sessionID := parts[3]
	selectedSkill := ""
	if action == "useskill" && len(i.MessageComponentData().Values) > 0 {
		selectedSkill = i.MessageComponentData().Values[0]
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	battle, outcomeNote, ended, err := h.processBattleTurnWithSkill(ctx, user.ID, sessionID, action, selectedSkill)
	if err != nil {
		switch {
		case errors.Is(err, session.ErrSessionNotFound):
			h.respondEphemeral(s, i, "⌛ Trận chiến này đã kết thúc hoặc hết thời gian.")
		case errors.Is(err, errNotSessionOwner):
			h.respondEphemeral(s, i, "Đây không phải trận chiến của bạn!")
		case errors.Is(err, engine.ErrInsufficientMP):
			h.respondEphemeral(s, i, "💙 Bạn không đủ MP để tung kỹ năng! Hãy đánh thường hoặc dùng bình mana.")
		case errors.Is(err, engine.ErrSkillOnCooldown):
			h.respondEphemeral(s, i, "⏳ Kỹ năng đang hồi chiêu! Hãy chọn kỹ năng khác hoặc đánh thường.")
		case errors.Is(err, errNoHealingPotion):
			h.respondEphemeral(s, i, "🧪 Bạn không có bình máu nào trong túi đồ! Hãy mua thêm ở `/shop`.")
		default:
			h.log.Error("battle: turn execution failed", "user_id", user.ID, "session_id", sessionID, "action", action, "error", err)
			h.respondEphemeral(s, i, "Có lỗi xảy ra khi xử lý lượt đánh. Vui lòng thử lại.")
		}
		return
	}

	embed, comps := ui.BattleView(sessionID, battle, outcomeNote, ended)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) processBattleTurn(
	ctx context.Context,
	userID string,
	sessionID string,
	action string,
) (*engine.BattleState, string, bool, error) {
	return h.processBattleTurnWithSkill(ctx, userID, sessionID, action, "")
}

func (h *RPGHandler) processBattleTurnWithSkill(
	ctx context.Context,
	userID string,
	sessionID string,
	action string,
	skillID string,
) (*engine.BattleState, string, bool, error) {
	var (
		snapshot    engine.BattleState
		outcomeNote string
		ended       bool
	)

	err := h.sessions.WithLock(sessionID, func(sess *session.Session) error {
		if sess.UserID != userID {
			return errNotSessionOwner
		}

		battle, ok := sess.Data.(*engine.BattleState)
		if !ok || battle == nil {
			return session.ErrSessionNotFound
		}

		h.sessions.Touch(sessionID, battleSessionTTL)

		switch action {
		case "attack":
			if err := battle.PlayerAttack(h.rng); err != nil {
				return err
			}
		case "skill":
			if err := battle.PlayerSkill(h.rng); err != nil {
				return err
			}
		case "useskill":
			if err := battle.PlayerUseSkillByID(skillID, h.rng); err != nil {
				return err
			}
		case "heal":
			potion, err := h.consumeBestHPPotion(ctx, userID, battle.PlayerMaxHP-battle.PlayerHP)
			if err != nil {
				return err
			}
			if err := battle.PlayerHeal(potion, h.rng); err != nil {
				return err
			}
		case "flee":
			if err := battle.PlayerFlee(h.rng); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown battle action %q", action)
		}

		if battle.Status != engine.BattleOngoing {
			note, finishErr := h.finalizeBattle(ctx, battle)
			if finishErr != nil {
				return finishErr
			}
			outcomeNote = note
			ended = true
			h.sessions.End(sessionID)
		}

		// Copy battle snapshot deeply under lock for safe rendering after lock release.
		snapshot = cloneBattleState(battle)
		return nil
	})
	if err != nil {
		return nil, "", false, err
	}

	return &snapshot, outcomeNote, ended, nil
}

func cloneBattleState(b *engine.BattleState) engine.BattleState {
	cp := *b
	cp.Log = append([]string(nil), b.Log...)
	cp.MonsterEffects = append([]model.ActiveEffect(nil), b.MonsterEffects...)
	cp.PlayerEffects = append([]model.ActiveEffect(nil), b.PlayerEffects...)
	cp.MonsterDrops = append([]model.LootDrop(nil), b.MonsterDrops...)
	cp.SkillCooldowns = make(map[string]int, len(b.SkillCooldowns))
	for k, v := range b.SkillCooldowns {
		cp.SkillCooldowns[k] = v
	}
	return cp
}

func (h *RPGHandler) consumeBestHPPotion(ctx context.Context, userID string, missingHP int) (model.ItemDef, error) {
	inv, err := h.store.GetInventory(ctx, userID)
	if err != nil {
		return model.ItemDef{}, err
	}

	// Order candidates: prefer small potion for small wounds, medium potion for larger wounds.
	order := []string{"hp_potion_small", "hp_potion_medium"}
	if missingHP >= 80 {
		order = []string{"hp_potion_medium", "hp_potion_small"}
	}

	owned := make(map[string]bool)
	for _, item := range inv {
		if item.Quantity > 0 && !item.Equipped {
			owned[item.ItemID] = true
		}
	}

	for _, id := range order {
		if !owned[id] {
			continue
		}
		if err := h.store.ConsumeItemByItemID(ctx, userID, id, 1); err != nil {
			if errors.Is(err, storage.ErrInsufficientQuantity) {
				continue
			}
			return model.ItemDef{}, err
		}
		def, _ := model.GetItem(id)
		return def, nil
	}

	return model.ItemDef{}, errNoHealingPotion
}

func (h *RPGHandler) finalizeBattle(ctx context.Context, battle *engine.BattleState) (string, error) {
	player, stats, _, err := h.loadProfile(ctx, battle.PlayerUserID)
	if err != nil {
		return "", err
	}

	switch battle.Status {
	case engine.BattleWon:
		note, err := h.grantBattleVictoryRewards(ctx, battle, 0)
		if err != nil {
			return "", err
		}
		h.recordQuestEvent(ctx, battle.PlayerUserID, model.QuestEventHuntWin, 1)
		for _, achNote := range h.recordAchievementEventNotes(ctx, battle.PlayerUserID, model.AchEventHuntWin, 1, false) {
			note += "\n" + achNote
		}
		if lvls, pErr := h.store.AddActivePetExp(ctx, battle.PlayerUserID, max(int64(15), battle.MonsterExpReward/3), model.MaxPetLevel, model.PetExpToNextLevel); pErr == nil && lvls > 0 {
			note += fmt.Sprintf("\n🐾 **Pet đồng hành đã lên +%d cấp!**", lvls)
		}
		return note, nil

	case engine.BattleLost:
		goldLoss := min(int64(50), player.Gold/10)
		player.Gold = max(int64(0), player.Gold-goldLoss)
		// Revive back at town with 30% HP & MP so the player is never soft-locked at 0 HP.
		player.HP = max(1, stats.MaxHP*30/100)
		player.MP = max(battle.PlayerMP, stats.MaxMP*30/100)
		if err := h.store.UpdatePlayer(ctx, player); err != nil {
			return "", err
		}
		if goldLoss > 0 {
			return fmt.Sprintf("Bạn được đưa về làng hồi sức (30%% HP) và đánh rơi **%d Vàng**.", goldLoss), nil
		}
		return "Bạn được đưa về làng hồi sức (30% HP).", nil

	case engine.BattleFled:
		player.HP = battle.PlayerHP
		player.MP = battle.PlayerMP
		if err := h.store.UpdatePlayer(ctx, player); err != nil {
			return "", err
		}
		return "Bạn đã rút lui an toàn khỏi trận chiến.", nil
	}

	return "", nil
}
