package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdAchievement() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "achievement",
			Description: "Xem thành tựu đã đạt được và trang bị Danh hiệu hiển thị trên /profile",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderAchievementView(ctx, user.ID, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			if err != nil {
				h.respondEphemeral(s, i, "Không thể tải danh sách thành tựu.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleAchievementInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:ach:title:<userID>
	if len(parts) < 4 || parts[2] != "title" || parts[3] != user.ID || len(data.Values) == 0 {
		h.respondEphemeral(s, i, "Bảng thành tựu này không thuộc về bạn!")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	achID := data.Values[0]
	player, err := h.store.GetPlayer(ctx, user.ID)
	if err != nil {
		return
	}
	notice := ""
	if achID == "none" {
		player.ActiveTitle = ""
		_ = h.store.UpdatePlayer(ctx, player)
		notice = "Đã gỡ danh hiệu hiển thị."
	} else {
		def, ok := model.GetAchievement(achID)
		rows, _ := h.store.GetPlayerAchievements(ctx, user.ID)
		if !ok || !rows[achID].Unlocked {
			h.respondEphemeral(s, i, "Bạn chưa mở khóa thành tựu này!")
			return
		}
		player.ActiveTitle = def.Title
		_ = h.store.UpdatePlayer(ctx, player)
		notice = fmt.Sprintf("🏅 Đã đeo danh hiệu **「%s」**!", def.Title)
	}

	embed, comps, err := h.renderAchievementView(ctx, user.ID, notice)
	if err == nil {
		h.updateMessage(s, i, embed, comps)
	}
}

func (h *RPGHandler) renderAchievementView(ctx context.Context, userID, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	rows, _ := h.store.GetPlayerAchievements(ctx, userID)
	all := model.AllAchievements()

	var lines []string
	var opts []discordgo.SelectMenuOption
	unlockedCount := 0
	for _, a := range all {
		pa := rows[a.ID]
		status := fmt.Sprintf("`%d/%d`", min(pa.Progress, a.Target), a.Target)
		if pa.Unlocked {
			unlockedCount++
			status = "✅ **Đã đạt**"
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       fmt.Sprintf("「%s」", a.Title),
				Value:       a.ID,
				Description: a.Name,
				Emoji:       &discordgo.ComponentEmoji{Name: a.Emoji},
			})
		}
		lines = append(lines, fmt.Sprintf("%s **%s** — %s\n└ %s • Danh hiệu: *「%s」*", a.Emoji, a.Name, status, a.Description, a.Title))
	}

	titleLabel := "_Chưa đeo_"
	if player.ActiveTitle != "" {
		titleLabel = fmt.Sprintf("**「%s」**", player.ActiveTitle)
	}
	desc := fmt.Sprintf("🏅 Danh hiệu đang đeo: %s • Đã đạt: `%d/%d`\n\n%s", titleLabel, unlockedCount, len(all), strings.Join(lines, "\n"))
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🏆 Thành Tựu & Danh Hiệu — %s", player.Name),
		Description: desc,
		Color:       ui.ColorGold,
	}

	var comps []discordgo.MessageComponent
	if len(opts) > 0 {
		opts = append(opts, discordgo.SelectMenuOption{Label: "Gỡ danh hiệu", Value: "none"})
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "ach", "title", userID),
					Placeholder: "Chọn danh hiệu muốn đeo...",
					Options:     opts,
				},
			},
		})
	}
	return embed, comps, nil
}

func (h *RPGHandler) recordAchievementEvent(ctx context.Context, userID string, event model.AchievementEvent, value int, isHighWater bool) {
	_ = h.recordAchievementEventNotes(ctx, userID, event, value, isHighWater)
}

func (h *RPGHandler) recordAchievementEventNotes(ctx context.Context, userID string, event model.AchievementEvent, value int, isHighWater bool) []string {
	if h.store == nil || userID == "" {
		return nil
	}
	var notes []string
	grantedGold := false
	var latestGold int64

	for _, a := range model.AchievementsForEvent(event) {
		unlocked, _, err := h.store.UpdateAchievementProgress(ctx, userID, a.ID, value, a.Target, a.IsHighWater || isHighWater)
		if err != nil || !unlocked {
			continue
		}
		var rewardParts []string
		if a.RewardGold > 0 {
			if p, pErr := h.store.GetPlayer(ctx, userID); pErr == nil {
				p.Gold += a.RewardGold
				if uErr := h.store.UpdatePlayer(ctx, p); uErr == nil {
					grantedGold = true
					latestGold = p.Gold
				}
			}
			rewardParts = append(rewardParts, fmt.Sprintf("+%d Vàng", a.RewardGold))
		}
		if a.RewardItemID != "" && a.RewardItemQty > 0 {
			if def, ok := model.GetItem(a.RewardItemID); ok {
				_, _ = h.store.AddItem(ctx, userID, def.ID, a.RewardItemQty, def.Stackable, string(def.Rarity))
				rewardParts = append(rewardParts, fmt.Sprintf("+%dx %s %s", a.RewardItemQty, def.Emoji, def.Name))
			}
		}
		note := fmt.Sprintf("🏆 **Mở khóa thành tựu:** %s **%s** — Danh hiệu *「%s」*", a.Emoji, a.Name, a.Title)
		if len(rewardParts) > 0 {
			note += fmt.Sprintf(" (%s)", strings.Join(rewardParts, ", "))
		}
		notes = append(notes, note)
	}

	if grantedGold && event != model.AchEventGold {
		notes = append(notes, h.recordAchievementEventNotes(ctx, userID, model.AchEventGold, int(latestGold), true)...)
	}
	return notes
}
