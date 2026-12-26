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

func (h *RPGHandler) cmdInventory() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "inventory",
			Description: "Xem túi đồ, dùng vật phẩm tiêu hao hoặc trang bị/tháo vũ khí giáp",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			player, err := h.store.GetPlayer(ctx, user.ID)
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Hãy dùng `/start` trước.")
				return
			}
			if err != nil {
				h.log.Error("inventory: load player failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể mở túi đồ lúc này.")
				return
			}

			items, err := h.store.GetInventory(ctx, user.ID)
			if err != nil {
				h.log.Error("inventory: load items failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể tải danh sách vật phẩm.")
				return
			}

			embed, comps := ui.InventoryView(user.ID, player, items, 1, "")
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleInventoryInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected:
	// - rpg:inv:page:<userID>:<dir>:<page>[:<mode>]
	// - rpg:inv:mode:<userID>:<mode>:<page>
	// - rpg:inv:<use|sell|salvage>:<userID>:<page>
	if len(parts) < 5 {
		h.respondEphemeral(s, i, "Tương tác túi đồ không hợp lệ.")
		return
	}

	op := parts[2]
	ownerID := parts[3]
	if ownerID != user.ID {
		h.respondEphemeral(s, i, "Đây là túi đồ của người chơi khác! Dùng `/inventory` để mở túi đồ của bạn.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	page := 1
	mode := "use"
	sellQty := 1
	notice := ""

	switch op {
	case "page":
		if len(parts) >= 6 {
			if p, err := strconv.Atoi(parts[5]); err == nil {
				page = p
			}
		}
		if len(parts) >= 7 {
			mode = parts[6]
		}
		if len(parts) >= 8 {
			if q, err := strconv.Atoi(parts[7]); err == nil {
				sellQty = q
			}
		}
	case "mode":
		mode = parts[4]
		if len(parts) >= 6 {
			if p, err := strconv.Atoi(parts[5]); err == nil {
				page = p
			}
		}
		if len(parts) >= 7 {
			if q, err := strconv.Atoi(parts[6]); err == nil {
				sellQty = q
			}
		}
	case "sellqty":
		mode = "sell"
		if q, err := strconv.Atoi(parts[4]); err == nil {
			sellQty = q
		}
		if len(parts) >= 6 {
			if p, err := strconv.Atoi(parts[5]); err == nil {
				page = p
			}
		}
	case "use", "sell", "salvage":
		mode = op
		if p, err := strconv.Atoi(parts[4]); err == nil {
			page = p
		}
		if op == "sell" && len(parts) >= 6 {
			if q, err := strconv.Atoi(parts[5]); err == nil {
				sellQty = q
			}
		}
		if len(data.Values) == 0 {
			h.respondEphemeral(s, i, "Vui lòng chọn một vật phẩm.")
			return
		}
		invID, err := strconv.ParseInt(data.Values[0], 10, 64)
		if err != nil {
			h.respondEphemeral(s, i, "Vật phẩm không hợp lệ.")
			return
		}
		switch op {
		case "use":
			notice, err = h.useOrToggleInventoryItem(ctx, user.ID, invID)
		case "sell":
			notice, err = h.sellInventoryItem(ctx, user.ID, invID, sellQty)
		case "salvage":
			notice, err = h.salvageInventoryItem(ctx, user.ID, invID)
		}
		if err != nil {
			h.respondEphemeral(s, i, err.Error())
			return
		}
	default:
		return
	}

	player, err := h.store.GetPlayer(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể tải lại thông tin nhân vật.")
		return
	}
	items, err := h.store.GetInventory(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể tải lại túi đồ.")
		return
	}

	embed, comps := ui.InventoryViewFull(user.ID, player, items, page, mode, sellQty, notice)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) useOrToggleInventoryItem(ctx context.Context, userID string, inventoryID int64) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("⚔️ Không thể dùng hoặc đổi trang bị trong túi đồ khi đang ở giữa trận chiến! Hãy dùng nút trong trận hoặc kết thúc trận trước.")
	}

	player, stats, _, err := h.loadProfile(ctx, userID)
	if err != nil {
		return "", errors.New("Không tìm thấy nhân vật.")
	}

	invItem, err := h.store.GetInventoryItem(ctx, userID, inventoryID)
	if errors.Is(err, storage.ErrNotFound) {
		return "", errors.New("Vật phẩm này không còn trong túi đồ của bạn.")
	}
	if err != nil {
		return "", fmt.Errorf("lỗi tải vật phẩm: %w", err)
	}

	def, ok := model.GetItem(invItem.ItemID)
	if !ok {
		return "", errors.New("Vật phẩm không xác định.")
	}

	if def.IsConsumable() {
		if err := h.store.RemoveItemByID(ctx, userID, invItem.ID, 1); err != nil {
			return "", errors.New("Không đủ số lượng vật phẩm để sử dụng.")
		}

		var effects []string
		if def.HealHP > 0 {
			before := player.HP
			player.HP = min(stats.MaxHP, player.HP+def.HealHP)
			effects = append(effects, fmt.Sprintf("+%d HP (%d/%d)", player.HP-before, player.HP, stats.MaxHP))
		}
		if def.HealMP > 0 {
			before := player.MP
			player.MP = min(stats.MaxMP, player.MP+def.HealMP)
			effects = append(effects, fmt.Sprintf("+%d MP (%d/%d)", player.MP-before, player.MP, stats.MaxMP))
		}
		if def.RestoreStamina > 0 {
			before := player.Stamina
			player.Stamina = min(player.MaxStamina, player.Stamina+def.RestoreStamina)
			effects = append(effects, fmt.Sprintf("+%d Stamina (%d/%d)", player.Stamina-before, player.Stamina, player.MaxStamina))
		}

		if err := h.store.UpdatePlayer(ctx, player); err != nil {
			return "", fmt.Errorf("không thể cập nhật nhân vật: %w", err)
		}
		return fmt.Sprintf("✅ Đã dùng %s **%s**: %s", def.Emoji, def.Name, joinEffects(effects)), nil
	}

	if def.IsEquipment() {
		if !invItem.Equipped && player.Level < def.MinLevel {
			return "", fmt.Errorf("🔒 Cần đạt **Lv.%d** để trang bị %s **%s**.", def.MinLevel, def.Emoji, def.Name)
		}

		nextEquipped := !invItem.Equipped
		var conflictIDs []string
		if nextEquipped {
			conflictIDs = model.ItemIDsBySlot(def.Slot)
		}
		if err := h.store.SetItemEquipped(ctx, userID, invItem.ID, nextEquipped, conflictIDs); err != nil {
			return "", fmt.Errorf("không thể cập nhật trang bị: %w", err)
		}

		// Clamp player's current HP/MP if unequipping reduced full effective MaxHP/MaxMP (including Pet & Guild).
		if newStats, _, _, sErr := h.computeFullEffectiveStats(ctx, player); sErr == nil {
			changed := false
			if player.HP > newStats.MaxHP {
				player.HP = newStats.MaxHP
				changed = true
			}
			if player.MP > newStats.MaxMP {
				player.MP = newStats.MaxMP
				changed = true
			}
			if changed {
				_ = h.store.UpdatePlayer(ctx, player)
			}
		}

		if nextEquipped {
			return fmt.Sprintf("✅ Đã trang bị %s (%s)!", ui.FormatInventoryItemTitle(def, *invItem), ui.FormatInventoryItemStats(def, *invItem)), nil
		}
		return fmt.Sprintf("📦 Đã tháo %s.", ui.FormatInventoryItemTitle(def, *invItem)), nil
	}

	return "", errors.New("Vật phẩm này không thể sử dụng trực tiếp.")
}

func (h *RPGHandler) sellInventoryItem(ctx context.Context, userID string, inventoryID int64, qty int) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("⚔️ Không thể bán vật phẩm khi đang ở giữa trận chiến!")
	}
	invItem, err := h.store.GetInventoryItem(ctx, userID, inventoryID)
	if errors.Is(err, storage.ErrNotFound) {
		return "", errors.New("Vật phẩm không còn trong túi đồ của bạn.")
	}
	if err != nil {
		return "", fmt.Errorf("lỗi tải vật phẩm: %w", err)
	}
	if invItem.Equipped {
		return "", errors.New("🔒 Hãy tháo trang bị ra trước khi bán!")
	}
	def, ok := model.GetItem(invItem.ItemID)
	if !ok {
		return "", errors.New("Vật phẩm không xác định.")
	}
	if qty <= 0 || qty > invItem.Quantity {
		qty = invItem.Quantity
	}
	newGold, err := h.store.SellItemTx(ctx, userID, invItem.ID, qty, def.SellPrice)
	if errors.Is(err, storage.ErrItemEquipped) {
		return "", errors.New("🔒 Hãy tháo trang bị ra trước khi bán!")
	}
	if errors.Is(err, storage.ErrInsufficientQuantity) {
		return "", errors.New("Không đủ số lượng để bán.")
	}
	if err != nil {
		return "", fmt.Errorf("bán vật phẩm thất bại: %w", err)
	}
	msg := fmt.Sprintf("💰 Đã bán %s `x%d` nhận **+%d Vàng** (Số dư: `%d Vàng`).", ui.FormatInventoryItemTitle(def, *invItem), qty, def.SellPrice*int64(qty), newGold)
	for _, n := range h.recordAchievementEventNotes(ctx, userID, model.AchEventGold, int(newGold), true) {
		msg += "\n" + n
	}
	return msg, nil
}

func (h *RPGHandler) salvageInventoryItem(ctx context.Context, userID string, inventoryID int64) (string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return "", errors.New("⚔️ Không thể phân giải trang bị khi đang ở giữa trận chiến!")
	}
	invItem, err := h.store.GetInventoryItem(ctx, userID, inventoryID)
	if errors.Is(err, storage.ErrNotFound) {
		return "", errors.New("Vật phẩm không còn trong túi đồ của bạn.")
	}
	if err != nil {
		return "", fmt.Errorf("lỗi tải vật phẩm: %w", err)
	}
	if invItem.Equipped {
		return "", errors.New("🔒 Hãy tháo trang bị ra trước khi phân giải!")
	}
	def, ok := model.GetItem(invItem.ItemID)
	if !ok || !def.IsEquipment() {
		return "", errors.New("Chỉ có thể phân giải **trang bị** (vũ khí, giáp, phụ kiện).")
	}
	rarity := model.Rarity(invItem.Rarity)
	if rarity == "" {
		rarity = def.Rarity
	}
	rewards := engine.ComputeSalvageRewards(rarity, invItem.UpgradeLevel, h.rng)
	if err := h.store.SalvageItemTx(ctx, userID, invItem.ID, rewards); err != nil {
		if errors.Is(err, storage.ErrItemEquipped) {
			return "", errors.New("🔒 Hãy tháo trang bị ra trước khi phân giải!")
		}
		return "", fmt.Errorf("phân giải thất bại: %w", err)
	}
	var parts []string
	if q := rewards["upgrade_stone"]; q > 0 {
		parts = append(parts, fmt.Sprintf("+%d 💎 Đá Cường Hóa", q))
	}
	if q := rewards["rare_essence"]; q > 0 {
		parts = append(parts, fmt.Sprintf("+%d ✨ Tinh Hoa Cổ Đại", q))
	}
	return fmt.Sprintf("♻️ Đã phân giải %s nhận %s!", ui.FormatInventoryItemTitle(def, *invItem), strings.Join(parts, ", ")), nil
}

func joinEffects(parts []string) string {
	if len(parts) == 0 {
		return "không có thay đổi"
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += ", " + p
	}
	return out
}
