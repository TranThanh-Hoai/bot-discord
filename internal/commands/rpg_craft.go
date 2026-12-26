package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdCraft() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "craft",
			Description: "Chế tạo trang bị và vật phẩm hiếm từ Tinh Hoa Cổ Đại & Đá Cường Hóa",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderCraftView(ctx, user.ID, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			if err != nil {
				h.respondEphemeral(s, i, "Không thể mở xưởng chế tác lúc này.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleCraftInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:craft:make:<userID>
	if len(parts) < 4 || parts[2] != "make" || parts[3] != user.ID {
		h.respondEphemeral(s, i, "Xưởng chế tác này không thuộc về bạn!")
		return
	}
	if len(data.Values) == 0 {
		return
	}
	if rem, ok := h.cooldowns.TryAcquire(user.ID, "craft", shopCooldown); !ok {
		h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ %s rồi chế tạo tiếp!", formatRemainingDuration(rem)))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	notice, err := h.performCraft(ctx, user.ID, data.Values[0])
	if err != nil {
		notice = "❌ " + err.Error()
	}
	embed, comps, rErr := h.renderCraftView(ctx, user.ID, notice)
	if rErr != nil {
		h.respondEphemeral(s, i, notice)
		return
	}
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) renderCraftView(ctx context.Context, userID, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	stones, _ := h.store.CountItemQuantity(ctx, userID, "upgrade_stone")
	essences, _ := h.store.CountItemQuantity(ctx, userID, "rare_essence")

	recipes := model.AllRecipes()
	var lines []string
	var opts []discordgo.SelectMenuOption
	for idx, r := range recipes {
		def, ok := model.GetItem(r.ResultID)
		if !ok {
			continue
		}
		var reqs []string
		for _, ing := range r.Ingredients {
			if mDef, ok := model.GetItem(ing.ItemID); ok {
				reqs = append(reqs, fmt.Sprintf("%s%dx", mDef.Emoji, ing.Qty))
			}
		}
		reqs = append(reqs, fmt.Sprintf("💰%d", r.GoldCost))
		rInfo := model.GetRarityInfo(r.Rarity)
		lines = append(lines, fmt.Sprintf("**%d.** %s %s **%s** (`%s`) — %s\n└ %s",
			idx+1, rInfo.Emoji, def.Emoji, def.Name, rInfo.Name, strings.Join(reqs, " + "), ui.FormatItemSummary(def)))

		opts = append(opts, discordgo.SelectMenuOption{
			Label:       ui.TruncateRune(fmt.Sprintf("%s (%s) — %d Vàng", def.Name, rInfo.Name, r.GoldCost), 95),
			Value:       r.ID,
			Description: ui.TruncateRune(strings.Join(reqs, " + "), 95),
			Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
		})
	}

	header := fmt.Sprintf("💰 **Vàng:** `%d` • 💎 **Đá CH:** `%d` • ✨ **Tinh Hoa:** `%d`", player.Gold, stones, essences)
	if notice != "" {
		header = fmt.Sprintf("> %s\n\n%s", notice, header)
	}
	embed := &discordgo.MessageEmbed{
		Title:       "🔨 Xưởng Chế Tác (/craft)",
		Description: header + "\n\n" + strings.Join(lines, "\n"),
		Color:       ui.ColorGold,
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Trang bị chế tạo sẽ tự động roll các dòng chỉ số phụ (substats) theo độ hiếm!",
		},
	}
	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "craft", "make", userID),
					Placeholder: "Chọn công thức muốn chế tạo...",
					Options:     opts,
				},
			},
		},
	}
	return embed, comps, nil
}

func (h *RPGHandler) performCraft(ctx context.Context, userID, recipeID string) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("Không thể chế tạo khi đang trong trận chiến!")
	}
	recipe, ok := model.GetRecipe(recipeID)
	if !ok {
		return "", errors.New("Công thức không tồn tại.")
	}
	def, ok := model.GetItem(recipe.ResultID)
	if !ok {
		return "", errors.New("Vật phẩm đích không tồn tại.")
	}

	ings := make(map[string]int, len(recipe.Ingredients))
	for _, ing := range recipe.Ingredients {
		ings[ing.ItemID] = ing.Qty
	}
	metaJSON := "{}"
	if def.IsEquipment() {
		subs := engine.RollSubstats(recipe.Rarity, h.rng)
		metaJSON = model.ItemMetadata{Substats: subs}.Marshal()
	}

	item, newGold, err := h.store.CraftItemTx(
		ctx,
		userID,
		recipe.GoldCost,
		ings,
		def.ID,
		recipe.ResultQty,
		def.Stackable,
		string(recipe.Rarity),
		metaJSON,
	)
	if errors.Is(err, storage.ErrInsufficientGold) {
		return "", fmt.Errorf("Không đủ Vàng (cần **%d Vàng**).", recipe.GoldCost)
	}
	if errors.Is(err, storage.ErrInsufficientQuantity) {
		return "", errors.New("Không đủ nguyên liệu chế tạo (Đá Cường Hóa / Tinh Hoa Cổ Đại).")
	}
	if err != nil {
		return "", fmt.Errorf("chế tạo thất bại: %w", err)
	}

	msg := fmt.Sprintf("🎉 Đã chế tạo thành công %s! (Số dư: `%d Vàng`)", ui.FormatInventoryItemTitle(def, *item), newGold)
	for _, achNote := range h.recordAchievementEventNotes(ctx, userID, model.AchEventCraft, 1, false) {
		msg += "\n" + achNote
	}
	return msg, nil
}
