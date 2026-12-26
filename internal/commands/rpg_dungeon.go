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
	"bot-discord/internal/rpg/session"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	dungeonStaminaCost = 15
	dungeonSessionTTL  = 10 * time.Minute
	dungeonCooldown    = 8 * time.Second
)

func (h *RPGHandler) cmdDungeon() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "dungeon",
			Description: "Leo Tháp Cổ Đại (Quái → Chọn Buff Roguelike → Boss tầng) để kiếm đồ hiếm",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}

			if rem, ok := h.cooldowns.TryAcquire(user.ID, "dungeon", dungeonCooldown); !ok {
				h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ **%s** trước khi vào Tháp tiếp.", formatRemainingDuration(rem)))
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			sess, ds, err := h.startDungeon(ctx, user.ID)
			if err != nil {
				h.cooldowns.Reset(user.ID, "dungeon")
				switch {
				case errors.Is(err, storage.ErrNotFound):
					h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				case errors.Is(err, session.ErrUserHasActiveSession):
					h.respondEphemeral(s, i, "⚔️ Bạn đang có một phiên chiến đấu/phiêu lưu đang diễn ra!")
				case errors.Is(err, errNotEnoughStamina):
					h.respondEphemeral(s, i, fmt.Sprintf("⚡ Cần **%d Stamina** để vào Tháp Cổ Đại! Dùng `/daily` hoặc chờ hồi Stamina.", dungeonStaminaCost))
				default:
					h.log.Error("dungeon: start failed", "user_id", user.ID, "error", err)
					h.respondEphemeral(s, i, "Không thể mở Tháp Cổ Đại lúc này.")
				}
				return
			}

			embed, comps := ui.DungeonBattleView(sess.ID, ds, "", false)
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) startDungeon(ctx context.Context, userID string) (*session.Session, *engine.DungeonState, error) {
	player, stats, _, err := h.loadProfile(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if player.Stamina < dungeonStaminaCost {
		return nil, nil, errNotEnoughStamina
	}

	startFloor := max(1, player.TowerFloor+1)
	ds := engine.NewDungeonState(player, stats, startFloor, h.rng)
	sess, err := h.sessions.Create(userID, "dungeon", dungeonSessionTTL, ds)
	if err != nil {
		return nil, nil, err
	}

	player.Stamina -= dungeonStaminaCost
	if err := h.store.UpdatePlayer(ctx, player); err != nil {
		h.sessions.End(sess.ID)
		return nil, nil, err
	}
	return sess, ds, nil
}

func (h *RPGHandler) handleDungeonInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected:
	// - rpg:dungeon:<attack|skill|heal|flee|useskill>:<sessionID>
	// - rpg:dungeon:buff:<sessionID>:<buffID>
	if len(parts) < 4 {
		h.respondEphemeral(s, i, "Thao tác Tháp không hợp lệ.")
		return
	}
	action := parts[2]
	sessionID := parts[3]
	extra := ""
	if action == "useskill" && len(data.Values) > 0 {
		extra = data.Values[0]
	} else if action == "buff" && len(parts) >= 5 {
		extra = parts[4]
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	ds, note, ended, err := h.processDungeonAction(ctx, user.ID, sessionID, action, extra)
	if err != nil {
		switch {
		case errors.Is(err, session.ErrSessionNotFound):
			h.respondEphemeral(s, i, "⌛ Phiên leo Tháp đã kết thúc hoặc hết hạn.")
		case errors.Is(err, errNotSessionOwner):
			h.respondEphemeral(s, i, "Đây không phải phiên leo Tháp của bạn!")
		case errors.Is(err, engine.ErrInsufficientMP):
			h.respondEphemeral(s, i, "💙 Không đủ MP để tung kỹ năng!")
		case errors.Is(err, engine.ErrSkillOnCooldown):
			h.respondEphemeral(s, i, "⏳ Kỹ năng đang hồi chiêu!")
		case errors.Is(err, errNoHealingPotion):
			h.respondEphemeral(s, i, "🧪 Bạn không có bình máu trong túi đồ!")
		default:
			h.log.Error("dungeon: action failed", "user_id", user.ID, "action", action, "error", err)
			h.respondEphemeral(s, i, "Lỗi xử lý hành động trong Tháp.")
		}
		return
	}

	if ds.Stage == engine.DungeonBuffEvent && !ended {
		embed, comps := ui.DungeonBuffView(sessionID, ds, note)
		h.updateMessage(s, i, embed, comps)
		return
	}
	embed, comps := ui.DungeonBattleView(sessionID, ds, note, ended)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) processDungeonAction(
	ctx context.Context,
	userID string,
	sessionID string,
	action string,
	extra string,
) (*engine.DungeonState, string, bool, error) {
	var (
		snapshot engine.DungeonState
		note     string
		ended    bool
	)

	err := h.sessions.WithLock(sessionID, func(sess *session.Session) error {
		if sess.UserID != userID {
			return errNotSessionOwner
		}
		ds, ok := sess.Data.(*engine.DungeonState)
		if !ok || ds == nil {
			return session.ErrSessionNotFound
		}
		h.sessions.Touch(sessionID, dungeonSessionTTL)

		if action == "buff" {
			if ds.Stage != engine.DungeonBuffEvent {
				return errors.New("không ở giai đoạn chọn buff")
			}
			buff, found := model.GetDungeonBuff(extra)
			if !found {
				return errors.New("buff không hợp lệ")
			}
			player, err := h.store.GetPlayer(ctx, userID)
			if err != nil {
				return err
			}
			ds.ApplyBuff(player, buff, h.rng)
			note = fmt.Sprintf("Đã nhận buff **%s %s** — Boss tầng xuất hiện!", buff.Emoji, buff.Name)
			snapshot = cloneDungeonState(ds)
			return nil
		}

		b := ds.Battle
		if b == nil {
			return session.ErrSessionNotFound
		}

		switch action {
		case "attack":
			if err := b.PlayerAttack(h.rng); err != nil {
				return err
			}
		case "skill":
			if err := b.PlayerSkill(h.rng); err != nil {
				return err
			}
		case "useskill":
			if err := b.PlayerUseSkillByID(extra, h.rng); err != nil {
				return err
			}
		case "heal":
			potion, err := h.consumeBestHPPotion(ctx, userID, b.PlayerMaxHP-b.PlayerHP)
			if err != nil {
				return err
			}
			if err := b.PlayerHeal(potion, h.rng); err != nil {
				return err
			}
		case "flee":
			b.Status = engine.BattleFled
			if player, pErr := h.store.GetPlayer(ctx, userID); pErr == nil {
				player.HP = max(1, b.PlayerHP)
				player.MP = max(0, b.PlayerMP)
				_ = h.store.UpdatePlayer(ctx, player)
			}
			note = fmt.Sprintf("Bạn đã rút lui khỏi **Tháp Tầng %d**.", ds.Floor)
			ds.Stage = engine.DungeonFailed
			ended = true
			h.sessions.End(sessionID)
		default:
			return fmt.Errorf("unknown dungeon action %q", action)
		}

		if !ended && b.Status == engine.BattleWon {
			rewardNote, err := h.grantBattleVictoryRewards(ctx, b, ds.Floor)
			if err != nil {
				return err
			}
			ds.CurrentHP = max(1, b.PlayerHP)
			ds.CurrentMP = max(0, b.PlayerMP)

			if ds.Stage == engine.DungeonCombat {
				ds.Stage = engine.DungeonBuffEvent
				ds.RollBuffChoices(h.rng)
				note = rewardNote
			} else if ds.Stage == engine.DungeonBoss {
				ds.Stage = engine.DungeonCleared
				player, pErr := h.store.GetPlayer(ctx, userID)
				if pErr == nil && ds.Floor > player.TowerFloor {
					player.TowerFloor = ds.Floor
					_ = h.store.UpdatePlayer(ctx, player)
				}
				h.recordQuestEvent(ctx, userID, model.QuestEventDungeonWin, 1)
				for _, achNote := range h.recordAchievementEventNotes(ctx, userID, model.AchEventTowerFloor, ds.Floor, true) {
					rewardNote += "\n" + achNote
				}
				if lvls, pErr := h.store.AddActivePetExp(ctx, userID, 40, model.MaxPetLevel, model.PetExpToNextLevel); pErr == nil && lvls > 0 {
					rewardNote += fmt.Sprintf("\n🐾 **Pet đồng hành đã lên +%d cấp!**", lvls)
				}
				note = fmt.Sprintf("🎉 **CHINH PHỤC TẦNG %d!**\n%s", ds.Floor, rewardNote)
				ended = true
				h.sessions.End(sessionID)
			}
		} else if !ended && b.Status == engine.BattleLost {
			ds.Stage = engine.DungeonFailed
			player, stats, _, err := h.loadProfile(ctx, userID)
			if err == nil {
				player.HP = max(1, stats.MaxHP*30/100)
				player.MP = max(0, stats.MaxMP*30/100)
				_ = h.store.UpdatePlayer(ctx, player)
			}
			note = fmt.Sprintf("💀 Bạn đã gục ngã tại **Tháp Tầng %d** và được đưa về làng hồi sức (30%% HP).", ds.Floor)
			ended = true
			h.sessions.End(sessionID)
		}

		snapshot = cloneDungeonState(ds)
		return nil
	})
	if err != nil {
		return nil, "", false, err
	}
	return &snapshot, note, ended, nil
}

func (h *RPGHandler) grantBattleVictoryRewards(ctx context.Context, battle *engine.BattleState, floorBonus int) (string, error) {
	battle.FloorBonus = floorBonus
	rewards := battle.RollVictoryRewards(h.rng)

	player, err := h.store.GetPlayer(ctx, battle.PlayerUserID)
	if err != nil {
		return "", err
	}
	player.HP = battle.PlayerHP
	player.MP = battle.PlayerMP
	player.Gold += rewards.Gold

	totalExp := rewards.Exp
	guildExpBonus := int64(0)
	if g, gErr := h.store.GetPlayerGuild(ctx, player.UserID); gErr == nil && g != nil {
		totalExp, guildExpBonus = engine.ApplyGuildExpBuff(rewards.Exp, g.Level)
	}

	levelsGained, err := engine.ApplyExp(player, totalExp)
	if err != nil {
		return "", err
	}
	if levelsGained > 0 {
		newStats, _, _, sErr := h.computeFullEffectiveStats(ctx, player)
		if sErr != nil {
			equipped, _ := h.store.GetEquippedItems(ctx, player.UserID)
			newStats = engine.ComputeEffectiveStats(player, equipped)
		}
		player.HP = newStats.MaxHP
		player.MP = newStats.MaxMP
	}
	if err := h.store.UpdatePlayer(ctx, player); err != nil {
		return "", err
	}

	var achNotes []string
	achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, player.UserID, model.AchEventLevel, player.Level, true)...)
	achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, player.UserID, model.AchEventGold, int(player.Gold), true)...)

	var dropParts []string
	for _, drop := range rewards.Drops {
		rarity := drop.Rarity
		if rarity == "" {
			rarity = drop.Item.Rarity
		}
		if _, addErr := h.store.AddItemWithMeta(
			ctx,
			player.UserID,
			drop.Item.ID,
			drop.Quantity,
			drop.Item.Stackable,
			string(rarity),
			drop.MetadataJSON,
		); addErr != nil {
			h.log.Warn("battle: failed to grant loot", "user_id", player.UserID, "item_id", drop.Item.ID, "error", addErr)
			continue
		}
		if drop.Item.IsEquipment() {
			rInfo := model.GetRarityInfo(rarity)
			dropParts = append(dropParts, fmt.Sprintf("%s%s **%s**", rInfo.Emoji, drop.Item.Emoji, drop.Item.Name))
		} else {
			dropParts = append(dropParts, fmt.Sprintf("%s **%s** x%d", drop.Item.Emoji, drop.Item.Name, drop.Quantity))
		}
	}

	var summary []string
	expLine := fmt.Sprintf("⭐ **+%d EXP**", totalExp)
	if guildExpBonus > 0 {
		expLine += fmt.Sprintf(" *(+%d Guild)*", guildExpBonus)
	}
	summary = append(summary, fmt.Sprintf("%s • 💰 **+%d Vàng**", expLine, rewards.Gold))
	if len(dropParts) > 0 {
		summary = append(summary, fmt.Sprintf("🎒 Nhặt được: %s", strings.Join(dropParts, ", ")))
	}
	if levelsGained > 0 {
		summary = append(summary, fmt.Sprintf("🎉 **LÊN CẤP! Lv.%d** — HP & MP đã hồi đầy!", player.Level))
	}
	summary = append(summary, achNotes...)
	return strings.Join(summary, "\n"), nil
}

func cloneDungeonState(ds *engine.DungeonState) engine.DungeonState {
	cp := *ds
	if ds.Battle != nil {
		bCopy := *ds.Battle
		bCopy.Log = append([]string(nil), ds.Battle.Log...)
		bCopy.MonsterEffects = append([]model.ActiveEffect(nil), ds.Battle.MonsterEffects...)
		bCopy.SkillCooldowns = make(map[string]int, len(ds.Battle.SkillCooldowns))
		for k, v := range ds.Battle.SkillCooldowns {
			bCopy.SkillCooldowns[k] = v
		}
		cp.Battle = &bCopy
	}
	cp.ActiveBuffs = append([]model.DungeonBuff(nil), ds.ActiveBuffs...)
	cp.BuffChoices = append([]model.DungeonBuff(nil), ds.BuffChoices...)
	return cp
}
