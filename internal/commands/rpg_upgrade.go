package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdUpgrade() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "upgrade",
			Description: "Cường hóa trang bị (+1, +2...) bằng Vàng và Đá Cường Hóa",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderUpgradeView(ctx, user.ID, 0, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				return
			}
			if err != nil {
				h.log.Error("upgrade: render failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể mở lò rèn lúc này.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleUpgradeInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected:
	// - rpg:upgrade:select:<userID>
	// - rpg:upgrade:go:<userID>:<invID>
	// - rpg:upgrade:protect:<userID>:<invID>
	if len(parts) < 4 {
		h.respondEphemeral(s, i, "Tương tác lò rèn không hợp lệ.")
		return
	}
	op := parts[2]
	if parts[3] != user.ID {
		h.respondEphemeral(s, i, "Lò rèn này thuộc về người chơi khác! Dùng `/upgrade` để mở của bạn.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	var (
		selectedID int64
		notice     string
	)

	switch op {
	case "select":
		if len(data.Values) == 0 {
			return
		}
		id, err := strconv.ParseInt(data.Values[0], 10, 64)
		if err != nil {
			h.respondEphemeral(s, i, "Trang bị không hợp lệ.")
			return
		}
		selectedID = id
	case "go", "protect":
		if len(parts) < 5 {
			h.respondEphemeral(s, i, "Thiếu ID trang bị.")
			return
		}
		id, err := strconv.ParseInt(parts[4], 10, 64)
		if err != nil {
			h.respondEphemeral(s, i, "ID trang bị không hợp lệ.")
			return
		}
		selectedID = id
		if rem, ok := h.cooldowns.TryAcquire(user.ID, "upgrade", shopCooldown); !ok {
			h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ %s rồi cường hóa tiếp!", formatRemainingDuration(rem)))
			return
		}
		notice, err = h.performUpgrade(ctx, user.ID, selectedID, op == "protect")
		if err != nil {
			notice = "❌ " + err.Error()
		}
	default:
		return
	}

	embed, comps, err := h.renderUpgradeView(ctx, user.ID, selectedID, notice)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể cập nhật lò rèn.")
		return
	}
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) renderUpgradeView(
	ctx context.Context,
	userID string,
	selectedID int64,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	inv, err := h.store.GetInventory(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	var equipment []storage.InventoryItem
	var selected *storage.InventoryItem
	for idx := range inv {
		item := inv[idx]
		if def, ok := model.GetItem(item.ItemID); ok && def.IsEquipment() {
			equipment = append(equipment, item)
			if item.ID == selectedID {
				cp := item
				selected = &cp
			}
		}
	}
	if selected == nil && len(equipment) > 0 {
		cp := equipment[0]
		selected = &cp
	}

	stones, _ := h.store.CountItemQuantity(ctx, userID, "upgrade_stone")
	scrolls, _ := h.store.CountItemQuantity(ctx, userID, "protection_scroll")

	embed, comps := ui.UpgradeView(userID, player, equipment, selected, stones, scrolls, notice)
	return embed, comps, nil
}

func (h *RPGHandler) performUpgrade(ctx context.Context, userID string, inventoryID int64, useProtection bool) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("Không thể cường hóa khi đang trong trận chiến!")
	}

	invItem, err := h.store.GetInventoryItem(ctx, userID, inventoryID)
	if err != nil {
		return "", errors.New("Không tìm thấy trang bị trong túi đồ.")
	}
	def, ok := model.GetItem(invItem.ItemID)
	if !ok || !def.IsEquipment() {
		return "", errors.New("Vật phẩm này không thể cường hóa.")
	}
	if invItem.UpgradeLevel >= engine.MaxUpgradeLevel {
		return "", errors.New("Trang bị đã đạt cấp cường hóa tối đa!")
	}

	spec := engine.ComputeUpgradeSpec(invItem.UpgradeLevel)
	success := h.rng.Float64() < spec.SuccessRate
	newLevel := invItem.UpgradeLevel
	if success {
		newLevel = spec.TargetLevel
	} else if spec.DropOnFail && !useProtection {
		newLevel = max(0, invItem.UpgradeLevel-1)
	}

	_, err = h.store.UpgradeItemTx(
		ctx,
		userID,
		invItem.ID,
		spec.GoldCost,
		"upgrade_stone",
		spec.StoneCost,
		"protection_scroll",
		useProtection,
		newLevel,
	)
	if errors.Is(err, storage.ErrInsufficientGold) {
		return "", fmt.Errorf("Không đủ Vàng (cần **%d Vàng**).", spec.GoldCost)
	}
	if errors.Is(err, storage.ErrInsufficientQuantity) {
		if useProtection {
			return "", errors.New("Không đủ **Đá Cường Hóa** hoặc **Bùa Bảo Vệ**.")
		}
		return "", fmt.Errorf("Không đủ **Đá Cường Hóa** (cần **%d**).", spec.StoneCost)
	}
	if err != nil {
		return "", fmt.Errorf("lỗi cường hóa: %w", err)
	}

	h.recordQuestEvent(ctx, userID, model.QuestEventUpgrade, 1)

	if success {
		return fmt.Sprintf("🎉 **THÀNH CÔNG!** %s **%s** đã tăng lên **`+%d`**!", def.Emoji, def.Name, newLevel), nil
	}
	if useProtection {
		return fmt.Sprintf("💨 Cường hóa thất bại, nhưng **📜 Bùa Bảo Vệ** đã giữ nguyên %s **%s** ở **`+%d`**!", def.Emoji, def.Name, newLevel), nil
	}
	if newLevel < invItem.UpgradeLevel {
		return fmt.Sprintf("💔 Cường hóa thất bại! %s **%s** bị giảm từ `+%d` xuống **`+%d`**.", def.Emoji, def.Name, invItem.UpgradeLevel, newLevel), nil
	}
	return fmt.Sprintf("💨 Cường hóa thất bại! %s **%s** giữ nguyên ở **`+%d`**.", def.Emoji, def.Name, newLevel), nil
}
