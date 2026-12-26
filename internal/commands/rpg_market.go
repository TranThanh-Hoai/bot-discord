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
	marketPageSize      = 6
	marketTTL           = 7 * 24 * time.Hour
	marketSearchMaxByte = 40
)

func (h *RPGHandler) cmdMarket() Command {
	minOne := 1.0
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "market",
			Description: "Sàn giao dịch bất đồng bộ (thuế sàn 5% khi bán thành công)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "browse",
					Description: "Xem, lọc & mua nhanh vật phẩm đang treo bán trên sàn",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "page", Description: "Số trang", Required: false},
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "rarity",
							Description: "Lọc theo độ hiếm",
							Required:    false,
							Choices: []*discordgo.ApplicationCommandOptionChoice{
								{Name: "⚪ Common", Value: string(model.RarityCommon)},
								{Name: "🟢 Uncommon", Value: string(model.RarityUncommon)},
								{Name: "🔵 Rare", Value: string(model.RarityRare)},
								{Name: "🟣 Epic", Value: string(model.RarityEpic)},
								{Name: "🟡 Legendary", Value: string(model.RarityLegendary)},
							},
						},
						{Type: discordgo.ApplicationCommandOptionString, Name: "search", Description: "Tìm theo tên hoặc mã vật phẩm", Required: false},
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "sort",
							Description: "Sắp xếp danh sách",
							Required:    false,
							Choices: []*discordgo.ApplicationCommandOptionChoice{
								{Name: "Mới nhất", Value: "newest"},
								{Name: "Giá tăng dần", Value: "price_asc"},
								{Name: "Giá giảm dần", Value: "price_desc"},
							},
						},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "list",
					Description: "Treo bán vật phẩm chưa mặc từ túi đồ (mở bảng chọn)",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "price", Description: "Giá bán (Vàng)", Required: true, MinValue: &minOne},
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "quantity", Description: "Số lượng muốn bán (đồ xếp chồng; để trống = toàn bộ)", Required: false, MinValue: &minOne},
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
				_, _ = h.store.ExpireMarketListingsTx(ctx, h.now())
				page := 1
				rarity, search, sortBy := "", "", "newest"
				for _, o := range subOpt.Options {
					switch o.Name {
					case "page":
						if o.IntValue() > 0 {
							page = int(o.IntValue())
						}
					case "rarity":
						rarity = o.StringValue()
					case "search":
						search = o.StringValue()
					case "sort":
						sortBy = o.StringValue()
					}
				}
				embed, comps := h.renderMarketBrowse(ctx, page, rarity, search, sortBy, "")
				h.respondEmbed(s, i, embed, comps)

			case "list":
				if _, active := h.sessions.GetByUser(user.ID); active {
					h.respondEphemeral(s, i, "⚔️ Không thể treo bán vật phẩm khi đang ở giữa trận chiến!")
					return
				}
				var price int64
				var qty int
				for _, o := range subOpt.Options {
					switch o.Name {
					case "price":
						price = o.IntValue()
					case "quantity":
						qty = int(o.IntValue())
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
					if qty > 0 && it.Quantity < qty {
						continue
					}
					def, ok := model.GetItem(it.ItemID)
					if !ok {
						continue
					}
					sellQty := it.Quantity
					if qty > 0 {
						sellQty = qty
					}
					opts = append(opts, discordgo.SelectMenuOption{
						Label:       ui.TruncateRune(fmt.Sprintf("%s (bán x%d / có x%d)", ui.FormatInventoryItemPlainTitle(def, it), sellQty, it.Quantity), 95),
						Value:       fmt.Sprintf("%d", it.ID),
						Description: ui.TruncateRune(ui.FormatInventoryItemStats(def, it), 95),
						Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
					})
				}
				if len(opts) == 0 {
					if qty > 0 {
						h.respondEphemeral(s, i, fmt.Sprintf("Bạn không có vật phẩm chưa mặc nào đủ số lượng **x%d** để treo bán.", qty))
					} else {
						h.respondEphemeral(s, i, "Bạn không có vật phẩm chưa trang bị nào để treo bán.")
					}
					return
				}
				qtyLabel := "toàn bộ stack"
				if qty > 0 {
					qtyLabel = fmt.Sprintf("x%d", qty)
				}
				_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: fmt.Sprintf("Chọn vật phẩm để treo bán (**%s**) với giá **%d Vàng** (thuế sàn **5%%** khi bán thành công):", qtyLabel, price),
						Flags:   discordgo.MessageFlagsEphemeral,
						Components: []discordgo.MessageComponent{
							discordgo.ActionsRow{
								Components: []discordgo.MessageComponent{
									discordgo.SelectMenu{
										MenuType:    discordgo.StringSelectMenu,
										CustomID:    interactions.BuildCustomID("rpg", "market", "listpick", user.ID, fmt.Sprintf("%d", price), fmt.Sprintf("%d", qty)),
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
				_, _ = h.store.ExpireMarketListingsTx(ctx, h.now())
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
					Footer:      &discordgo.MessageEmbedFooter{Text: "Dùng /market cancel listing_id:<ID> để hủy và nhận lại đồ • Đơn quá 7 ngày tự hoàn trả"},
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
	// - rpg:market:listpick:<userID>:<price>[:<qty>]
	// - rpg:market:page:<page>[:<sort>:<rarity>:<search>]
	// - rpg:market:quickbuy:<page>:<sort>:<rarity>:<search>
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
		if _, active := h.sessions.GetByUser(user.ID); active {
			h.respondEphemeral(s, i, "⚔️ Không thể treo bán vật phẩm khi đang ở giữa trận chiến!")
			return
		}
		price, err := strconv.ParseInt(parts[4], 10, 64)
		if err != nil || price <= 0 {
			return
		}
		qty := 0
		if len(parts) >= 6 {
			qty, _ = strconv.Atoi(parts[5])
		}
		invID, err := strconv.ParseInt(data.Values[0], 10, 64)
		if err != nil {
			return
		}
		ml, err := h.store.ListMarketItemQtyTx(ctx, user.ID, invID, qty, price, marketTTL)
		if errors.Is(err, storage.ErrItemEquipped) {
			h.respondEphemeral(s, i, "🔒 Hãy tháo trang bị trước khi treo bán!")
			return
		}
		if errors.Is(err, storage.ErrInsufficientQuantity) {
			h.respondEphemeral(s, i, "❌ Số lượng vật phẩm trong túi không đủ để treo bán!")
			return
		}
		if err != nil {
			h.respondEphemeral(s, i, "❌ Treo bán thất bại: "+err.Error())
			return
		}
		h.respondEphemeral(s, i, fmt.Sprintf("🏪 Đã treo bán đơn **#%d**: %s với giá **%d Vàng** (hết hạn sau 7 ngày, thuế 5%%)!", ml.ID, formatMarketItemTitle(*ml), ml.Price))

	case "page":
		page, sortBy, rarity, search := parseMarketBrowseState(parts[3:])
		embed, comps := h.renderMarketBrowse(ctx, page, rarity, search, sortBy, "")
		h.updateMessage(s, i, embed, comps)

	case "quickbuy":
		if len(data.Values) == 0 {
			return
		}
		if rem, ok := h.cooldowns.TryAcquire(user.ID, "market_buy", shopCooldown); !ok {
			h.respondEphemeral(s, i, fmt.Sprintf("⏳ Thao tác quá nhanh, chờ %s nhé!", formatRemainingDuration(rem)))
			return
		}
		listingID, err := strconv.ParseInt(data.Values[0], 10, 64)
		if err != nil || listingID <= 0 {
			return
		}
		msg, err := h.buyMarketListing(ctx, user.ID, listingID)
		if err != nil {
			h.respondEphemeral(s, i, "❌ "+err.Error())
			return
		}
		page, sortBy, rarity, search := parseMarketBrowseState(parts[3:])
		embed, comps := h.renderMarketBrowse(ctx, page, rarity, search, sortBy, msg)
		h.updateMessage(s, i, embed, comps)
	}
}

func parseMarketBrowseState(args []string) (page int, sortBy, rarity, search string) {
	page = 1
	sortBy = "newest"
	if len(args) >= 1 {
		if p, err := strconv.Atoi(args[0]); err == nil && p > 0 {
			page = p
		}
	}
	if len(args) >= 2 && args[1] != "" {
		sortBy = args[1]
	}
	if len(args) >= 3 {
		rarity = args[2]
	}
	if len(args) >= 4 {
		search = args[3]
	}
	return page, sortBy, rarity, search
}

func sanitizeMarketSearch(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, ":", ""))
	if len(s) <= marketSearchMaxByte {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if b.Len()+len(string(r)) > marketSearchMaxByte {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func buildMarketFilter(rarity, search, sortBy string) (storage.MarketFilter, string) {
	cleanSearch := sanitizeMarketSearch(search)
	cleanRarity := strings.ToLower(strings.TrimSpace(rarity))
	switch cleanRarity {
	case string(model.RarityCommon), string(model.RarityUncommon), string(model.RarityRare),
		string(model.RarityEpic), string(model.RarityLegendary):
	default:
		cleanRarity = ""
	}
	switch sortBy {
	case "price_asc", "price_desc", "newest":
	default:
		sortBy = "newest"
	}

	filter := storage.MarketFilter{
		Rarity: cleanRarity,
		Sort:   sortBy,
	}
	if cleanSearch != "" {
		filter.SearchActive = true
		q := strings.ToLower(cleanSearch)
		for _, def := range model.AllItems() {
			if strings.Contains(strings.ToLower(def.Name), q) || strings.Contains(strings.ToLower(def.ID), q) {
				filter.ItemIDs = append(filter.ItemIDs, def.ID)
			}
		}
	}
	return filter, cleanSearch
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
	if seller, sErr := h.store.GetPlayer(ctx, ml.SellerID); sErr == nil {
		h.recordAchievementEvent(ctx, ml.SellerID, model.AchEventGold, int(seller.Gold), true)
	}
	return fmt.Sprintf("🎉 Đã mua thành công đơn **#%d** (%s) với giá **%d Vàng**! *(Người bán nhận `%d`, thuế 5%%: `%d`)*", ml.ID, formatMarketItemTitle(*ml), ml.Price, proceeds, tax), nil
}

func (h *RPGHandler) renderMarketBrowse(
	ctx context.Context,
	page int,
	rarity, search, sortBy, notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	if page < 1 {
		page = 1
	}
	filter, cleanSearch := buildMarketFilter(rarity, search, sortBy)
	offset := (page - 1) * marketPageSize
	listings, err := h.store.ListActiveMarketListingsFiltered(ctx, filter, offset, marketPageSize+1)
	hasNext := len(listings) > marketPageSize
	if hasNext {
		listings = listings[:marketPageSize]
	}

	var headerTags []string
	if filter.Rarity != "" {
		headerTags = append(headerTags, fmt.Sprintf("Độ hiếm: **%s**", strings.ToUpper(filter.Rarity)))
	}
	if cleanSearch != "" {
		headerTags = append(headerTags, fmt.Sprintf("Từ khóa: **%s**", cleanSearch))
	}
	switch filter.Sort {
	case "price_asc":
		headerTags = append(headerTags, "Sắp xếp: **Giá tăng dần**")
	case "price_desc":
		headerTags = append(headerTags, "Sắp xếp: **Giá giảm dần**")
	}

	var lines []string
	if len(headerTags) > 0 {
		lines = append(lines, "🔎 "+strings.Join(headerTags, " • "), "")
	}
	if err != nil || len(listings) == 0 {
		lines = append(lines, "_Không tìm thấy vật phẩm nào đang treo bán phù hợp._")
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
		Footer:      &discordgo.MessageEmbedFooter{Text: "Chọn đơn ở menu bên dưới để mua nhanh hoặc /market buy • Thuế 5% • Hạn 7 ngày"},
	}

	var comps []discordgo.MessageComponent
	if len(listings) > 0 {
		var buyOpts []discordgo.SelectMenuOption
		for _, ml := range listings {
			def, ok := model.GetItem(ml.ItemID)
			emojiName := "📦"
			if ok && def.Emoji != "" {
				emojiName = def.Emoji
			}
			label := ui.TruncateRune(fmt.Sprintf("#%d %s — %d Vàng", ml.ID, formatMarketPlainTitle(ml), ml.Price), 95)
			buyOpts = append(buyOpts, discordgo.SelectMenuOption{
				Label:       label,
				Value:       fmt.Sprintf("%d", ml.ID),
				Description: ui.TruncateRune(fmt.Sprintf("Người bán: %s", ml.SellerName), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: emojiName},
			})
		}
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "market", "quickbuy", fmt.Sprintf("%d", page), filter.Sort, filter.Rarity, cleanSearch),
					Placeholder: "🛒 Chọn nhanh một đơn hàng để mua ngay...",
					Options:     buyOpts,
				},
			},
		})
	}

	if page > 1 || hasNext {
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Trước",
					Style:    discordgo.SecondaryButton,
					CustomID: interactions.BuildCustomID("rpg", "market", "page", fmt.Sprintf("%d", max(1, page-1)), filter.Sort, filter.Rarity, cleanSearch),
					Disabled: page <= 1,
				},
				discordgo.Button{
					Label:    "Sau",
					Style:    discordgo.SecondaryButton,
					CustomID: interactions.BuildCustomID("rpg", "market", "page", fmt.Sprintf("%d", page+1), filter.Sort, filter.Rarity, cleanSearch),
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

func formatMarketPlainTitle(ml storage.MarketListing) string {
	def, ok := model.GetItem(ml.ItemID)
	if !ok {
		return fmt.Sprintf("%s x%d", ml.ItemID, ml.Quantity)
	}
	return fmt.Sprintf("%s x%d", ui.FormatInventoryItemPlainTitle(def, storage.InventoryItem{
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
