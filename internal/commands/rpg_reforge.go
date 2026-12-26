package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	reforgeGoldCost int64 = 100
	reforgeStoneQty int   = 2
)

func (h *RPGHandler) cmdReforge() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "reforge",
			Description: "Tái rèn (reroll) dòng chỉ số phụ cho trang bị Uncommon trở lên",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderReforgeView(ctx, user.ID, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			if err != nil {
				h.respondEphemeral(s, i, "Không thể mở lò tái rèn lúc này.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleReforgeInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:reforge:roll:<userID>
	if len(parts) < 4 || parts[2] != "roll" || parts[3] != user.ID {
		h.respondEphemeral(s, i, "Lò tái rèn này không thuộc về bạn!")
		return
	}
	if len(data.Values) == 0 {
		return
	}
	invID, err := strconv.ParseInt(data.Values[0], 10, 64)
	if err != nil {
		return
	}
	if rem, ok := h.cooldowns.TryAcquire(user.ID, "reforge", shopCooldown); !ok {
		h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ %s rồi tái rèn tiếp!", formatRemainingDuration(rem)))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	notice, err := h.performReforge(ctx, user.ID, invID)
	if err != nil {
		notice = "❌ " + err.Error()
	}
	embed, comps, rErr := h.renderReforgeView(ctx, user.ID, notice)
	if rErr != nil {
		h.respondEphemeral(s, i, notice)
		return
	}
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) renderReforgeView(ctx context.Context, userID, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	inv, err := h.store.GetInventory(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	stones, _ := h.store.CountItemQuantity(ctx, userID, "upgrade_stone")

	const maxReforgeDisplayLines = 20
	var opts []discordgo.SelectMenuOption
	var lines []string
	totalEligible := 0
	for _, it := range inv {
		def, ok := model.GetItem(it.ItemID)
		if !ok || !def.IsEquipment() {
			continue
		}
		r := model.Rarity(it.Rarity)
		if r == "" {
			r = def.Rarity
		}
		if model.GetRarityInfo(r).SubstatCount <= 0 {
			continue
		}
		totalEligible++
		if len(lines) < maxReforgeDisplayLines {
			lines = append(lines, fmt.Sprintf("• %s — %s", ui.FormatInventoryItemTitle(def, it), ui.FormatInventoryItemStats(def, it)))
		}
		if len(opts) < 25 {
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       ui.TruncateRune(ui.FormatInventoryItemPlainTitle(def, it), 95),
				Value:       fmt.Sprintf("%d", it.ID),
				Description: ui.TruncateRune(ui.FormatInventoryItemStats(def, it), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
			})
		}
	}
	if totalEligible > maxReforgeDisplayLines {
		lines = append(lines, fmt.Sprintf("_... và %d trang bị khác (xem đầy đủ trong menu chọn bên dưới)._", totalEligible-maxReforgeDisplayLines))
	}

	header := fmt.Sprintf("💰 **Chi phí:** `%d Vàng` + `%d 💎 Đá Cường Hóa`\n💎 Đang có: `%d Đá` • 💰 `%d Vàng`", reforgeGoldCost, reforgeStoneQty, stones, player.Gold)
	if notice != "" {
		header = fmt.Sprintf("> %s\n\n%s", notice, header)
	}
	if len(lines) == 0 {
		lines = append(lines, "_Bạn chưa có trang bị từ Uncommon trở lên để tái rèn!_")
	}

	desc := header + "\n\n" + strings.Join(lines, "\n")
	if runes := []rune(desc); len(runes) > 3900 {
		desc = string(runes[:3897]) + "..."
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🔮 Lò Tái Rèn (/reforge)",
		Description: desc,
		Color:       ui.ColorPrimary,
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Giữ nguyên độ hiếm & cấp cường hóa (+N), chỉ roll lại dòng chỉ số phụ!",
		},
	}
	var comps []discordgo.MessageComponent
	if len(opts) > 0 {
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "reforge", "roll", userID),
					Placeholder: "Chọn trang bị để reroll chỉ số phụ...",
					Options:     opts,
				},
			},
		})
	}
	return embed, comps, nil
}

func (h *RPGHandler) performReforge(ctx context.Context, userID string, inventoryID int64) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("Không thể tái rèn khi đang trong trận chiến!")
	}
	invItem, err := h.store.GetInventoryItem(ctx, userID, inventoryID)
	if err != nil {
		return "", errors.New("Không tìm thấy trang bị.")
	}
	def, ok := model.GetItem(invItem.ItemID)
	if !ok || !def.IsEquipment() {
		return "", errors.New("Vật phẩm này không phải trang bị.")
	}
	rarity := model.Rarity(invItem.Rarity)
	if rarity == "" {
		rarity = def.Rarity
	}
	if model.GetRarityInfo(rarity).SubstatCount <= 0 {
		return "", errors.New("Trang bị Common không có dòng chỉ số phụ để tái rèn!")
	}

	newSubs := engine.RollSubstats(rarity, h.rng)
	metaJSON := model.ItemMetadata{Substats: newSubs}.Marshal()
	newGold, err := h.store.ReforgeItemTx(ctx, userID, invItem.ID, reforgeGoldCost, "upgrade_stone", reforgeStoneQty, metaJSON)
	if errors.Is(err, storage.ErrInsufficientGold) {
		return "", fmt.Errorf("Không đủ Vàng (cần **%d Vàng**).", reforgeGoldCost)
	}
	if errors.Is(err, storage.ErrInsufficientQuantity) {
		return "", fmt.Errorf("Không đủ **Đá Cường Hóa** (cần **%d**).", reforgeStoneQty)
	}
	if err != nil {
		return "", fmt.Errorf("tái rèn thất bại: %w", err)
	}
	return fmt.Sprintf("✨ Đã tái rèn %s! Dòng phụ mới: **%s** (Còn `%d Vàng`).", ui.FormatInventoryItemTitle(def, *invItem), newSubs.Summary(), newGold), nil
}
