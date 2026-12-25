package commands

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	marketPageSize = 6
	marketTTL      = 7 * 24 * time.Hour
)

func (h *RPGHandler) cmdMarket() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "market",
			Description: "Sàn giao dịch bất đồng bộ (thuế sàn 5% khi bán thành công)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "browse",
					Description: "Xem các vật phẩm đang treo bán trên sàn",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "page", Description: "Số trang", Required: false},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "list",
					Description: "Treo bán vật phẩm chưa mặc từ túi đồ (mở bảng chọn)",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "price", Description: "Giá bán (Vàng)", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "buy",
					Description: "Mua một đơn hàng trên sàn theo mã ID",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "listing_id", Description: "Mã đơn (#ID)", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "mine",
					Description: "Xem các đơn hàng bạn đang treo bán",
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "cancel",
					Description: "Hủy đơn hàng của bạn và nhận lại vật phẩm",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "listing_id", Description: "Mã đơn (#ID)", Required: true},
					},
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil || len(i.ApplicationCommandData().Options) == 0 {
				return
			}
			subOpt := i.ApplicationCommandData().Options[0]
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			switch subOpt.Name {
			case "browse":
				page := 1
				for _, o := range subOpt.Options {
					if o.Name == "page" && o.IntValue() > 0 {
						page = int(o.IntValue())
					}
				}
				embed, comps := h.renderMarketBrowse(ctx, page, "")
				h.respondEmbed(s, i, embed, comps)

			case "list":
				var price int64
				for _, o := range subOpt.Options {
					if o.Name == "price" {
						price = o.IntValue()
					}
				}
				if price <= 0 {
					h.respondEphemeral(s, i, "Giá bán phải lớn hơn 0 Vàng!")
					return
				}
				inv, err := h.store.GetInventory(ctx, user.ID)
				if err != nil {
					h.respondEphemeral(s, i, "Không thể tải túi đồ.")
					return
				}
				var opts []discordgo.SelectMenuOption
				for _, it := range inv {
					if it.Equipped || len(opts) >= 25 {
						continue
					}
					def, ok := model.GetItem(it.ItemID)
					if !ok {
						continue
					}
					opts = append(opts, discordgo.SelectMenuOption{
						Label:       fmt.Sprintf("%s (x%d)", ui.FormatInventoryItemTitle(def, it), it.Quantity),
						Value:       fmt.Sprintf("%d", it.ID),
						Description: ui.FormatInventoryItemStats(def, it),
						Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
					})
				}
				if len(opts) == 0 {
					h.respondEphemeral(s, i, "Bạn không có vật phẩm chưa trang bị nào để treo bán.")
					return
				}
				_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: fmt.Sprintf("Chọn vật phẩm để treo bán với giá **%d Vàng** (thuế sàn **5%%** khi bán thành công):", price),
						Flags:   discordgo.MessageFlagsEphemeral,
						Components: []discordgo.MessageComponent{
							discordgo.ActionsRow{
								Components: []discordgo.MessageComponent{
									discordgo.SelectMenu{
										MenuType:    discordgo.StringSelectMenu,
										CustomID:    interactions.BuildCustomID("rpg", "market", "listpick", user.ID, fmt.Sprintf("%d", price)),
										Placeholder: "Chọn vật phẩm treo bán...",
										Options:     opts,
									},
								},
							},
						},
					},
				})

			case "buy":
				var listingID int64
				for _, o := range subOpt.Options {
					if o.Name == "listing_id" {
						listingID = o.IntValue()
					}
				}
				msg, err := h.buyMarketListing(ctx, user.ID, listingID)
				if err != nil {
					h.respondEphemeral(s, i, "❌ "+err.Error())
					return
				}
				h.respondEphemeral(s, i, msg)

			case "mine":
				listings, err := h.store.ListSellerMarketListings(ctx, user.ID)
				if err != nil || len(listings) == 0 {
					h.respondEphemeral(s, i, "Bạn hiện không có đơn hàng nào đang treo bán.")
					return
				}
				var lines []string
				for _, ml := range listings {
					lines = append(lines, formatMarketLine(ml))
				}
				h.respondEmbed(s, i, &discordgo.MessageEmbed{
					Title:       "📋 Đơn Hàng Của Bạn",
					Description: strings.Join(lines, "\n"),
					Color:       ui.ColorPrimary,
					Footer:      &discordgo.MessageEmbedFooter{Text: "Dùng /market cancel listing_id:<ID> để hủy và nhận lại đồ"},
				}, nil)

			case "cancel":
				var listingID int64
				for _, o := range subOpt.Options {
					if o.Name == "listing_id" {
						listingID = o.IntValue()
					}
				}
				if _, err := h.store.CancelMarketListingTx(ctx, user.ID, listingID); err != nil {
					h.respondEphemeral(s, i, "❌ Không thể hủy đơn hàng (không tồn tại, không phải của bạn, hoặc đã kết thúc).")
					return
				}
				h.respondEphemeral(s, i, fmt.Sprintf("✅ Đã hủy đơn **#%d** và hoàn trả vật phẩm về túi đồ của bạn!", listingID))
			}
		},
	}
}

func (h *RPGHandler) handleMarketInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected:
	// - rpg:market:listpick:<userID>:<price>
	// - rpg:market:page:<page>
	if len(parts) < 4 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	switch parts[2] {
	case "listpick":
		if len(parts) < 5 || parts[3] != user.ID || len(data.Values) == 0 {
			return
		}
		price, err := strconv.ParseInt(parts[4], 10, 64)
		if err != nil || price <= 0 {
			return
		}
		invID, err := strconv.ParseInt(data.Values[0], 10, 64)
		if err != nil {
			return
		}
		ml, err := h.store.ListMarketItemTx(ctx, user.ID, invID, price, marketTTL)
		if errors.Is(err, storage.ErrItemEquipped) {
			h.respondEphemeral(s, i, "🔒 Hãy tháo trang bị trước khi treo bán!")
			return
		}
		if err != nil {
			h.respondEphemeral(s, i, "❌ Treo bán thất bại: "+err.Error())
			return
		}
		h.respondEphemeral(s, i, fmt.Sprintf("🏪 Đã treo bán đơn **#%d**: %s với giá **%d Vàng** (hết hạn sau 7 ngày, thuế 5%%)!", ml.ID, formatMarketItemTitle(*ml), ml.Price))

	case "page":
		page, _ := strconv.Atoi(parts[3])
		if page < 1 {
			page = 1
		}
		embed, comps := h.renderMarketBrowse(ctx, page, "")
		h.updateMessage(s, i, embed, comps)
	}
}

func (h *RPGHandler) buyMarketListing(ctx context.Context, buyerID string, listingID int64) (string, error) {
	ml, tax, proceeds, err := h.store.BuyMarketListingTx(ctx, buyerID, listingID, storage.MarketTaxRate)
	if errors.Is(err, storage.ErrNotFound) {
		return "", errors.New("Không tìm thấy đơn hàng này.")
	}
	if errors.Is(err, storage.ErrListingNotActive) {
		return "", errors.New("Đơn hàng đã được mua, bị hủy hoặc đã hết hạn.")
	}
	if errors.Is(err, storage.ErrCannotBuyOwnListing) {
		return "", errors.New("Bạn không thể tự mua đơn hàng của chính mình!")
	}
	if errors.Is(err, storage.ErrInsufficientGold) {
		return "", errors.New("Bạn không đủ Vàng để mua đơn hàng này.")
	}
	if err != nil {
		return "", fmt.Errorf("mua hàng thất bại: %w", err)
	}
	return fmt.Sprintf("🎉 Đã mua thành công đơn **#%d** (%s) với giá **%d Vàng**! *(Người bán nhận `%d`, thuế 5%%: `%d`)*", ml.ID, formatMarketItemTitle(*ml), ml.Price, proceeds, tax), nil
}

func (h *RPGHandler) renderMarketBrowse(ctx context.Context, page int, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * marketPageSize
	listings, err := h.store.ListActiveMarketListings(ctx, offset, marketPageSize+1)
	hasNext := len(listings) > marketPageSize
	if hasNext {
		listings = listings[:marketPageSize]
	}

	var lines []string
	if err != nil || len(listings) == 0 {
		lines = append(lines, "_Hiện chưa có vật phẩm nào đang treo bán trên sàn._")
	} else {
		for _, ml := range listings {
			lines = append(lines, formatMarketLine(ml))
		}
	}
	desc := strings.Join(lines, "\n")
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🏪 Sàn Giao Dịch (Trang %d)", page),
		Description: desc,
		Color:       ui.ColorGold,
		Footer:      &discordgo.MessageEmbedFooter{Text: "Dùng /market buy listing_id:<ID> để mua • Thuế sàn 5% • Hạn treo 7 ngày"},
	}
	var comps []discordgo.MessageComponent
	if page > 1 || hasNext {
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Trước",
					Style:    discordgo.SecondaryButton,
					CustomID: interactions.BuildCustomID("rpg", "market", "page", fmt.Sprintf("%d", max(1, page-1))),
					Disabled: page <= 1,
				},
				discordgo.Button{
					Label:    "Sau",
					Style:    discordgo.SecondaryButton,
					CustomID: interactions.BuildCustomID("rpg", "market", "page", fmt.Sprintf("%d", page+1)),
					Disabled: !hasNext,
				},
			},
		})
	}
	return embed, comps
}

func formatMarketItemTitle(ml storage.MarketListing) string {
	def, ok := model.GetItem(ml.ItemID)
	if !ok {
		return ml.ItemID
	}
	return fmt.Sprintf("%s x%d", ui.FormatInventoryItemTitle(def, storage.InventoryItem{
		ItemID:       ml.ItemID,
		Quantity:     ml.Quantity,
		UpgradeLevel: ml.UpgradeLevel,
		Rarity:       ml.Rarity,
		MetadataJSON: ml.MetadataJSON,
	}), ml.Quantity)
}

func formatMarketLine(ml storage.MarketListing) string {
	return fmt.Sprintf("`#%d` %s — 💰 **%d Vàng** *(bán bởi %s)*", ml.ID, formatMarketItemTitle(ml), ml.Price, ml.SellerName)
}
