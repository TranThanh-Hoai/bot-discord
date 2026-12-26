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
	worldBossHitCooldown = 6 * time.Second
	worldBossTTL         = 45 * time.Minute
)

func (h *RPGHandler) cmdBoss() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "boss",
			Description: "Tham gia săn World Boss cùng cả server",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "status",
					Description: "Xem tình trạng World Boss hiện tại hoặc đếm ngược xuất hiện",
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			h.socialMu.RLock()
			boss := h.worldBoss
			h.socialMu.RUnlock()
			if boss == nil || !boss.Snapshot().Active {
				h.respondEphemeral(s, i, h.worldBossStatusMessage(h.now().UTC()))
				return
			}
			embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), "")
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) spawnGlobalWorldBoss() (*engine.WorldBossState, bool) {
	now := h.now().UTC()
	h.socialMu.Lock()
	defer h.socialMu.Unlock()
	if h.worldBoss != nil {
		snap := h.worldBoss.Snapshot()
		if snap.Active && now.Before(snap.ExpiresAt) {
			return h.worldBoss, false
		}
	}
	wb := engine.NewWorldBoss(0, 0, worldBossTTL, h.rng)
	wb.SetNow(h.now)
	wb.SpawnedAt = now
	wb.ExpiresAt = now.Add(worldBossTTL)
	h.worldBoss = wb
	return h.worldBoss, true
}

// worldBossStatusMessage builds the status text shown when no World Boss is currently active.
func (h *RPGHandler) worldBossStatusMessage(now time.Time) string {
	h.socialMu.RLock()
	nextAt := h.nextWorldBossAt
	h.socialMu.RUnlock()
	if !nextAt.IsZero() && nextAt.After(now) {
		return fmt.Sprintf(
			"Hiện không có World Boss nào đang hoạt động.\n⏳ Đợt World Boss tiếp theo dự kiến xuất hiện sau **%s**!",
			formatRemainingDuration(nextAt.Sub(now)),
		)
	}
	return "Hiện không có World Boss nào đang hoạt động. World Boss sẽ tự động xuất hiện theo lịch của server!"
}

// StartWorldBossScheduler periodically spawns a World Boss in channelID if configured.
func (h *RPGHandler) StartWorldBossScheduler(ctx context.Context, s *discordgo.Session, channelID string, intervalMinutes int) {
	if channelID == "" {
		return
	}
	if intervalMinutes <= 0 {
		intervalMinutes = 180
	}
	interval := time.Duration(intervalMinutes) * time.Minute
	h.socialMu.Lock()
	h.nextWorldBossAt = h.now().UTC().Add(interval)
	h.socialMu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.socialMu.Lock()
				h.nextWorldBossAt = h.now().UTC().Add(interval)
				h.socialMu.Unlock()

				boss, spawned := h.spawnGlobalWorldBoss()
				if !spawned {
					continue
				}
				embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), "🚨 **SỰ KIỆN WORLD BOSS ĐÃ XUẤT HIỆN!**")
				if _, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
					Embeds:     []*discordgo.MessageEmbed{embed},
					Components: comps,
				}); err != nil {
					h.log.Error("world boss: failed to announce spawn", "channel_id", channelID, "error", err)
				}
			}
		}
	}()
}

func (h *RPGHandler) handleBossInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:boss:<attack|skill>:<bossID>
	if len(parts) != 4 {
		return
	}
	action := parts[2]
	bossID := parts[3]

	h.socialMu.RLock()
	boss := h.worldBoss
	h.socialMu.RUnlock()
	if boss == nil || boss.ID != bossID || !boss.Snapshot().Active {
		h.respondEphemeral(s, i, "⌛ World Boss này đã kết thúc!")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	player, stats, _, err := h.loadProfile(ctx, user.ID)
	if errors.Is(err, storage.ErrNotFound) {
		h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
		return
	}
	if err != nil {
		h.respondEphemeral(s, i, "Lỗi tải thông tin nhân vật.")
		return
	}

	if rem, ok := h.cooldowns.TryAcquire(user.ID, "boss_hit", worldBossHitCooldown); !ok {
		h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ **%s** trước khi tấn công tiếp!", formatRemainingDuration(rem)))
		return
	}

	res, err := boss.Attack(player, stats, action == "skill", h.rng)
	if err != nil {
		h.cooldowns.Reset(user.ID, "boss_hit")
		if errors.Is(err, engine.ErrBossSkillOnCooldown) {
			h.respondEphemeral(s, i, "⏳ "+err.Error())
		} else {
			h.respondEphemeral(s, i, "⌛ "+err.Error())
		}
		return
	}

	if res.Defeated {
		if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseDeferredMessageUpdate,
		}); err != nil {
			h.log.Error("world boss: failed to defer defeat update", "error", err)
		}
		note := h.distributeBossRewards(ctx, boss)
		embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), note)
		if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Embeds:     &[]*discordgo.MessageEmbed{embed},
			Components: &comps,
		}); err != nil {
			h.log.Error("world boss: failed to edit defeat message", "error", err)
		}
		return
	}

	note := fmt.Sprintf("⚔️ **%s** vừa gây **%d** sát thương!", player.Name, res.Damage)
	embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), note)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) distributeBossRewards(ctx context.Context, boss *engine.WorldBossState) string {
	snap := boss.Snapshot()
	contribs := boss.TopContributors()
	totalDmg := 0
	for _, c := range contribs {
		totalDmg += c.Damage
	}
	if totalDmg == 0 {
		return "Boss đã bị hạ gục!"
	}

	var lines []string
	lines = append(lines, fmt.Sprintf("🎉 **%s** đã bị hạ gục! Chia thưởng:", snap.Name))
	for _, c := range contribs {
		share := float64(c.Damage) / float64(totalDmg)
		gold := max(int64(25), int64(float64(snap.RewardGold)*share))
		exp := max(int64(20), int64(float64(snap.RewardExp)*share))
		lastHitTag := ""
		var achNotes []string
		if c.UserID == snap.LastHitUser {
			gold += 200
			lastHitTag = " 🏆*(Last Hit +200g)*"
			achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, c.UserID, model.AchEventBossLastHit, 1, false)...)
		}

		p, err := h.store.GetPlayer(ctx, c.UserID)
		if err != nil {
			continue
		}
		expBonus := int64(0)
		if g, gErr := h.store.GetPlayerGuild(ctx, c.UserID); gErr == nil && g != nil {
			exp, expBonus = engine.ApplyGuildExpBuff(exp, g.Level)
		}
		p.Gold += gold
		levelsGained, _ := engine.ApplyExp(p, exp)
		if levelsGained > 0 {
			if newStats, _, _, sErr := h.computeFullEffectiveStats(ctx, p); sErr == nil {
				p.HP = newStats.MaxHP
				p.MP = newStats.MaxMP
			}
		}
		_ = h.store.UpdatePlayer(ctx, p)

		achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, c.UserID, model.AchEventLevel, p.Level, true)...)
		achNotes = append(achNotes, h.recordAchievementEventNotes(ctx, c.UserID, model.AchEventGold, int(p.Gold), true)...)

		petExp := int64(60)
		if snap.GuildID > 0 {
			petExp = 40
		}
		petNote := ""
		if petLvls, pErr := h.store.AddActivePetExp(ctx, c.UserID, petExp, model.MaxPetLevel, model.PetExpToNextLevel); pErr == nil && petLvls > 0 {
			petNote = fmt.Sprintf(" 🐾*(Pet +%d Lv)*", petLvls)
		}

		// Bonus rare essence for top contributor or last hit
		if c.UserID == contribs[0].UserID || c.UserID == snap.LastHitUser {
			_, _ = h.store.AddItem(ctx, c.UserID, "rare_essence", 1, true, string(model.RarityEpic))
		}
		guildTag := ""
		if expBonus > 0 {
			guildTag = fmt.Sprintf(" *(+%d Guild)*", expBonus)
		}
		lines = append(lines, fmt.Sprintf("• **%s**: `+%d Vàng`, `+%d EXP`%s%s%s", c.Name, gold, exp, guildTag, lastHitTag, petNote))
		for _, an := range achNotes {
			lines = append(lines, "  └ "+an)
		}
	}

	if snap.GuildID > 0 {
		if g, lvls, err := h.store.AddGuildExp(ctx, snap.GuildID, 150, 200); err == nil {
			msg := fmt.Sprintf("🏰 Hội **%s** nhận `+150 EXP`, `+200 Quỹ`!", g.Name)
			if lvls > 0 {
				msg += fmt.Sprintf(" 🎉 Lên **Lv.%d**!", g.Level)
			}
			lines = append(lines, msg)
		}
	}
	return strings.Join(lines, "\n")
}
