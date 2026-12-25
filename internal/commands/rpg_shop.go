package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdShop() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "shop",
			Description: "Mở cửa hàng RPG để mua bình hồi phục và trang bị bằng vàng",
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
				h.log.Error("shop: load player failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Không thể mở cửa hàng lúc này.")
				return
			}

			embed, comps := ui.ShopView(user.ID, player, model.ShopItems(), 1, "")
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleShopInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected:
	// - rpg:shop:page:<userID>:<dir>:<page>[:<qty>]
	// - rpg:shop:qty:<userID>:<qty>:<page>
	// - rpg:shop:buy:<userID>:<page>[:<qty>]
	if len(parts) < 5 {
		h.respondEphemeral(s, i, "Tương tác cửa hàng không hợp lệ.")
		return
	}

	op := parts[2]
	ownerID := parts[3]
	if ownerID != user.ID {
		h.respondEphemeral(s, i, "Cửa hàng này thuộc về người chơi khác! Dùng `/shop` để mở cửa hàng của bạn.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	page := 1
	qty := 1
	notice := ""

	switch op {
	case "page":
		if len(parts) >= 6 {
			if p, err := strconv.Atoi(parts[5]); err == nil {
				page = p
			}
		}
		if len(parts) >= 7 {
			if q, err := strconv.Atoi(parts[6]); err == nil {
				qty = q
			}
		}
	case "qty":
		if q, err := strconv.Atoi(parts[4]); err == nil {
			qty = q
		}
		if len(parts) >= 6 {
			if p, err := strconv.Atoi(parts[5]); err == nil {
				page = p
			}
		}
	case "buy":
		if p, err := strconv.Atoi(parts[4]); err == nil {
			page = p
		}
		if len(parts) >= 6 {
			if q, err := strconv.Atoi(parts[5]); err == nil {
				qty = q
			}
		}
		if len(data.Values) == 0 {
			h.respondEphemeral(s, i, "Vui lòng chọn vật phẩm muốn mua.")
			return
		}
		if rem, ok := h.cooldowns.TryAcquire(user.ID, "shop_buy", shopCooldown); !ok {
			h.respondEphemeral(s, i, fmt.Sprintf("⏳ Thao tác quá nhanh, chờ %s nhé!", formatRemainingDuration(rem)))
			return
		}
		var err error
		notice, err = h.buyShopItemQty(ctx, user.ID, data.Values[0], qty)
		if err != nil {
			notice = err.Error()
		}
	default:
		return
	}

	player, err := h.store.GetPlayer(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể tải lại thông tin nhân vật.")
		return
	}

	embed, comps := ui.ShopViewWithQty(user.ID, player, model.ShopItems(), page, qty, notice)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) buyShopItem(ctx context.Context, userID, itemID string) (string, error) {
	return h.buyShopItemQty(ctx, userID, itemID, 1)
}

func (h *RPGHandler) buyShopItemQty(ctx context.Context, userID, itemID string, qty int) (string, error) {
	item, ok := model.GetItem(itemID)
	if !ok || !item.ShopListed {
		return "", errors.New("❌ Vật phẩm này không được bán trong cửa hàng.")
	}
	if qty <= 0 {
		qty = 1
	}
	if !item.Stackable {
		qty = 1
	}
	totalCost := item.BuyPrice * int64(qty)

	newGold, err := h.store.BuyItem(ctx, userID, item.ID, qty, totalCost, item.Stackable, string(item.Rarity))
	if errors.Is(err, storage.ErrInsufficientGold) {
		return "", fmt.Errorf("❌ Không đủ vàng để mua %s **%s** x%d (cần **%d Vàng**, bạn hiện có **%d Vàng**).", item.Emoji, item.Name, qty, totalCost, newGold)
	}
	if errors.Is(err, storage.ErrNotFound) {
		return "", errors.New("❌ Bạn chưa có nhân vật! Hãy dùng `/start`.")
	}
	if err != nil {
		return "", fmt.Errorf("❌ Mua vật phẩm thất bại: %w", err)
	}

	h.recordQuestEvent(ctx, userID, model.QuestEventShopBuy, 1)
	return fmt.Sprintf("✅ Đã mua %s **%s** `x%d` với giá **%d Vàng**! Số dư còn lại: **%d Vàng**.", item.Emoji, item.Name, qty, totalCost, newGold), nil
}
