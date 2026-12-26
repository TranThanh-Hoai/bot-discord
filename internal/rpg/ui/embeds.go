package ui

import (
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	ColorPrimary = 0x5865F2 // Blurple
	ColorSuccess = 0x57F287 // Green
	ColorWarning = 0xFEE75C // Yellow
	ColorDanger  = 0xED4245 // Red
	ColorGold    = 0xF1C40F // Gold

	InventoryPageSize = 5
	ShopPageSize      = 5
)

// ProgressBar renders an inline visual progress bar using block characters.
func ProgressBar(current, maxVal, width int) string {
	if width <= 0 {
		width = 10
	}
	if maxVal <= 0 {
		return strings.Repeat("░", width)
	}
	if current < 0 {
		current = 0
	}
	if current > maxVal {
		current = maxVal
	}
	filled := (current * width) / maxVal
	if current > 0 && filled == 0 {
		filled = 1
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// StartClassSelectView builds the onboarding Embed and Class Select Menu for /start.
func StartClassSelectView(userID string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	classes := model.AllClasses()
	fields := make([]*discordgo.MessageEmbedField, 0, len(classes))
	options := make([]discordgo.SelectMenuOption, 0, len(classes))

	for _, c := range classes {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name: fmt.Sprintf("%s %s", c.Emoji, c.Name),
			Value: fmt.Sprintf(
				"%s\n`HP:%d | MP:%d | ATK:%d | DEF:%d | CRIT:%.0f%%`\nKỹ năng: **%s** (%d MP)",
				c.Description, c.BaseHP, c.BaseMP, c.BaseATK, c.BaseDEF, c.BaseCritRate*100,
				c.StarterSkill.Name, c.StarterSkill.MPCost,
			),
			Inline: false,
		})
		options = append(options, discordgo.SelectMenuOption{
			Label:       c.Name,
			Value:       string(c.ID),
			Description: truncateRune(c.Description, 95),
			Emoji:       &discordgo.ComponentEmoji{Name: c.Emoji},
		})
	}

	embed := &discordgo.MessageEmbed{
		Title:       "⚔️ Khởi Đầu Hành Trình RPG",
		Description: "Chọn một **Class** bên dưới để bắt đầu cuộc phiêu lưu! Sau đó bạn sẽ đặt tên cho nhân vật của mình.",
		Color:       ColorPrimary,
		Fields:      fields,
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Mỗi tài khoản sở hữu 1 nhân vật • Tặng 50 Vàng + Bình Máu/Mana khởi đầu",
		},
	}

	components := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "start", "class", userID),
					Placeholder: "Chọn Class nhân vật...",
					Options:     options,
				},
			},
		},
	}

	return embed, components
}

// StartNameModal builds the Discord modal prompting the user to enter a character name.
func StartNameModal(userID string, classDef model.ClassDef) *discordgo.InteractionResponseData {
	return &discordgo.InteractionResponseData{
		CustomID: interactions.BuildCustomID("rpg", "start", "modal", userID, string(classDef.ID)),
		Title:    fmt.Sprintf("Tạo nhân vật — %s", classDef.Name),
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.TextInput{
						CustomID:    "character_name",
						Label:       "Tên nhân vật (2-24 ký tự)",
						Style:       discordgo.TextInputShort,
						Placeholder: "Ví dụ: Arthas, Lyra, Kael...",
						Required:    true,
						MinLength:   2,
						MaxLength:   24,
					},
				},
			},
		},
	}
}

// WelcomeEmbed renders the confirmation embed after a new character is created.
func WelcomeEmbed(p *storage.Player, classDef model.ClassDef) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title: fmt.Sprintf("🎉 Chào mừng %s gia nhập thế giới RPG!", p.Name),
		Description: fmt.Sprintf(
			"Bạn đã chọn Class **%s %s** và nhận được **%d Vàng**, **2x 🧪 Bình Máu Nhỏ**, **1x 💧 Bình Mana Nhỏ**.\n\n"+
				"• Dùng `/profile` để xem chỉ số chi tiết\n"+
				"• Dùng `/hunt` để săn quái kiếm EXP & Vàng\n"+
				"• Dùng `/shop` và `/inventory` để mua & trang bị đồ\n"+
				"• Dùng `/daily` để điểm danh nhận thưởng mỗi ngày",
			classDef.Emoji, classDef.Name, p.Gold,
		),
		Color: ColorSuccess,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "Chỉ số khởi đầu",
				Value:  fmt.Sprintf("❤️ HP: `%d` | 💙 MP: `%d` | ⚔️ ATK: `%d` | 🛡️ DEF: `%d` | 🎯 CRIT: `%.1f%%`", p.MaxHP, p.MaxMP, p.ATK, p.DEF, p.CritRate*100),
				Inline: false,
			},
		},
	}
}

// ProfileEmbed renders the character sheet with visual bars, effective stats, and equipped gear.
func ProfileEmbed(p *storage.Player, stats model.EffectiveStats, equipped []storage.InventoryItem) *discordgo.MessageEmbed {
	return ProfileEmbedWithPet(p, stats, equipped, nil)
}

// ProfileEmbedWithPet renders the character sheet including the active pet's level and bonus stats when provided.
func ProfileEmbedWithPet(p *storage.Player, stats model.EffectiveStats, equipped []storage.InventoryItem, activePet *storage.PlayerPet) *discordgo.MessageEmbed {
	classDef, ok := model.GetClass(model.ClassID(p.Class))
	classLabel := p.Class
	if ok {
		classLabel = fmt.Sprintf("%s %s", classDef.Emoji, classDef.Name)
	}
	if p.Subclass != "" {
		if sc, ok := model.GetSubclass(model.SubclassID(p.Subclass)); ok {
			classLabel = fmt.Sprintf("%s %s *(%s)*", sc.Emoji, sc.Name, classDef.Name)
		}
	}

	extraLines := ""
	if p.ActiveTitle != "" {
		extraLines += fmt.Sprintf(" • **Danh hiệu:** *「%s」*", p.ActiveTitle)
	}
	if activePet != nil {
		if pet, ok := model.GetPet(activePet.PetID); ok {
			petBonus := pet.StatsAtLevel(activePet.Level).Summary()
			extraLines += fmt.Sprintf("\n**Pet đồng hành:** %s %s `Lv.%d`", pet.Emoji, pet.Name, activePet.Level)
			if petBonus != "" {
				extraLines += fmt.Sprintf(" *(%s)*", petBonus)
			}
		}
	} else if p.ActivePetID != "" {
		if pet, ok := model.GetPet(p.ActivePetID); ok {
			extraLines += fmt.Sprintf("\n**Pet đồng hành:** %s %s", pet.Emoji, pet.Name)
		}
	}

	expNeeded := engine.ExpToNextLevel(p.Level)

	hpClamped := min(p.HP, stats.MaxHP)
	mpClamped := min(p.MP, stats.MaxMP)

	bars := fmt.Sprintf(
		"❤️ **HP:** `%d/%d` `%s`\n"+
			"💙 **MP:** `%d/%d` `%s`\n"+
			"⭐ **EXP:** `%d/%d` `%s`\n"+
			"⚡ **Stamina:** `%d/%d` `%s`",
		hpClamped, stats.MaxHP, ProgressBar(hpClamped, stats.MaxHP, 10),
		mpClamped, stats.MaxMP, ProgressBar(mpClamped, stats.MaxMP, 10),
		p.Exp, expNeeded, ProgressBar(int(p.Exp), int(expNeeded), 10),
		p.Stamina, p.MaxStamina, ProgressBar(p.Stamina, p.MaxStamina, 10),
	)

	statLines := fmt.Sprintf(
		"⚔️ **ATK:** `%d`%s\n🛡️ **DEF:** `%d`%s\n🎯 **CRIT:** `%.1f%%`%s\n💰 **Vàng:** `%d`\n🔥 **Daily Streak:** `%d ngày`\n🏰 **Tháp cao nhất:** `Tầng %d`",
		stats.ATK, formatBonusInt(stats.BonusATK),
		stats.DEF, formatBonusInt(stats.BonusDEF),
		stats.CritRate*100, formatBonusPct(stats.BonusCrit),
		p.Gold,
		p.DailyStreak,
		p.TowerFloor,
	)

	equipBySlot := map[model.EquipSlot]string{
		model.SlotWeapon:    "_Chưa trang bị_",
		model.SlotArmor:     "_Chưa trang bị_",
		model.SlotAccessory: "_Chưa trang bị_",
	}
	for _, inv := range equipped {
		if !inv.Equipped {
			continue
		}
		if def, exists := model.GetItem(inv.ItemID); exists && def.Slot != model.SlotNone {
			equipBySlot[def.Slot] = fmt.Sprintf("%s (%s)", FormatInventoryItemTitle(def, inv), FormatInventoryItemStats(def, inv))
		}
	}

	gearLines := fmt.Sprintf(
		"🗡️ **Vũ khí:** %s\n🛡️ **Giáp:** %s\n💍 **Phụ kiện:** %s",
		equipBySlot[model.SlotWeapon],
		equipBySlot[model.SlotArmor],
		equipBySlot[model.SlotAccessory],
	)

	return &discordgo.MessageEmbed{
		Title: fmt.Sprintf("📜 Hồ Sơ Nhân Vật — %s", p.Name),
		Description: fmt.Sprintf(
			"**Class:** %s • **Cấp độ:** `Lv.%d`%s",
			classLabel, p.Level, extraLines,
		),
		Color: ColorPrimary,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Trạng thái", Value: bars, Inline: false},
			{Name: "Chỉ số chiến đấu", Value: statLines, Inline: true},
			{Name: "Trang bị đang mặc", Value: gearLines, Inline: true},
		},
	}
}

// BattleView renders the turn-based combat Embed and its 4 action buttons.
func BattleView(
	sessionID string,
	b *engine.BattleState,
	outcomeNote string,
	disabled bool,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	color := ColorWarning
	title := fmt.Sprintf("⚔️ Chiến Đấu — %s (Lượt %d)", b.MonsterZone, b.Turn)
	switch b.Status {
	case engine.BattleWon:
		color = ColorSuccess
		title = fmt.Sprintf("🏆 Chiến Thắng! — %s", b.MonsterZone)
	case engine.BattleLost:
		color = ColorDanger
		title = fmt.Sprintf("💀 Thất Bại — %s", b.MonsterZone)
	case engine.BattleFled:
		color = ColorPrimary
		title = fmt.Sprintf("🏃 Đã Rút Lui — %s", b.MonsterZone)
	}

	monsterField := fmt.Sprintf(
		"❤️ HP: `%d/%d` `%s`\n⚔️ ATK: `%d` | 🛡️ DEF: `%d`%s",
		b.MonsterHP, b.MonsterMaxHP, ProgressBar(b.MonsterHP, b.MonsterMaxHP, 10),
		b.MonsterATK, b.MonsterDEF, formatEffectsLine(b.MonsterEffects),
	)

	shieldLine := ""
	if b.PlayerShield > 0 {
		shieldLine = fmt.Sprintf("\n🛡️ Khiên: `%d`", b.PlayerShield)
	}
	playerField := fmt.Sprintf(
		"❤️ HP: `%d/%d` `%s`\n💙 MP: `%d/%d` `%s`\n⚔️ ATK: `%d` | 🛡️ DEF: `%d`%s",
		b.PlayerHP, b.PlayerMaxHP, ProgressBar(b.PlayerHP, b.PlayerMaxHP, 10),
		b.PlayerMP, b.PlayerMaxMP, ProgressBar(b.PlayerMP, b.PlayerMaxMP, 10),
		b.PlayerATK, b.PlayerDEF, shieldLine,
	)

	logText := strings.Join(b.Log, "\n")
	if logText == "" {
		logText = "_Trận chiến bắt đầu!_"
	}

	fields := []*discordgo.MessageEmbedField{
		{
			Name:   fmt.Sprintf("%s %s (Lv.%d)", b.MonsterEmoji, b.MonsterName, b.MonsterLevel),
			Value:  monsterField,
			Inline: true,
		},
		{
			Name:   fmt.Sprintf("🧑 %s (Lv.%d)", b.PlayerName, b.PlayerLevel),
			Value:  playerField,
			Inline: true,
		},
		{
			Name:   "📖 Nhật ký chiến đấu",
			Value:  logText,
			Inline: false,
		},
	}

	if outcomeNote != "" {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:   "🎁 Kết quả",
			Value:  outcomeNote,
			Inline: false,
		})
	}

	embed := &discordgo.MessageEmbed{
		Title:  title,
		Color:  color,
		Fields: fields,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Kỹ năng: %s (%d MP) • Dùng Bình Máu từ /inventory hoặc /shop", b.Skill.Name, b.Skill.MPCost),
		},
	}

	skillDisabled := disabled || b.PlayerMP < b.Skill.MPCost || b.SkillCooldowns[b.Skill.ID] > 0
	var components []discordgo.MessageComponent
	if skillRow := buildSkillSelectMenu("battle", sessionID, b, disabled); skillRow != nil {
		components = append(components, *skillRow)
	}
	components = append(components, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Đánh",
				Style:    discordgo.PrimaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "⚔️"},
				CustomID: interactions.BuildCustomID("rpg", "battle", "attack", sessionID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    fmt.Sprintf("%s (%d MP)", b.Skill.Name, b.Skill.MPCost),
				Style:    discordgo.SuccessButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "✨"},
				CustomID: interactions.BuildCustomID("rpg", "battle", "skill", sessionID),
				Disabled: skillDisabled,
			},
			discordgo.Button{
				Label:    "Hồi máu",
				Style:    discordgo.SecondaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "🧪"},
				CustomID: interactions.BuildCustomID("rpg", "battle", "heal", sessionID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    "Chạy",
				Style:    discordgo.DangerButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "🏃"},
				CustomID: interactions.BuildCustomID("rpg", "battle", "flee", sessionID),
				Disabled: disabled,
			},
		},
	})

	return embed, components
}

// InventoryView renders a paginated inventory embed with item action Select Menu and page buttons.
func InventoryView(
	userID string,
	p *storage.Player,
	items []storage.InventoryItem,
	page int,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	return InventoryViewWithMode(userID, p, items, page, "use", notice)
}

// InventoryViewWithMode renders a paginated inventory embed supporting "use", "sell", and "salvage" modes.
func InventoryViewWithMode(
	userID string,
	p *storage.Player,
	items []storage.InventoryItem,
	page int,
	mode string,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	return InventoryViewFull(userID, p, items, page, mode, 1, notice)
}

// InventoryViewFull renders a paginated inventory embed with mode and bulk sell quantity (1, 5, or 0 for all).
func InventoryViewFull(
	userID string,
	p *storage.Player,
	items []storage.InventoryItem,
	page int,
	mode string,
	sellQty int,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	if mode != "sell" && mode != "salvage" {
		mode = "use"
	}
	if sellQty != 5 && sellQty != 0 {
		sellQty = 1
	}
	totalPages := max(1, (len(items)+InventoryPageSize-1)/InventoryPageSize)
	page = clamp(page, 1, totalPages)

	start := (page - 1) * InventoryPageSize
	end := min(len(items), start+InventoryPageSize)

	var lines []string
	var options []discordgo.SelectMenuOption

	if len(items) == 0 {
		lines = append(lines, "_Túi đồ trống. Hãy đi `/hunt` hoặc ghé `/shop` để mua vật phẩm!_")
	} else {
		for idx := start; idx < end; idx++ {
			inv := items[idx]
			def, ok := model.GetItem(inv.ItemID)
			if !ok {
				lines = append(lines, fmt.Sprintf("`#%d` `%s` x%d", inv.ID, inv.ItemID, inv.Quantity))
				continue
			}

			tag := ""
			actionLabel := "Dùng"
			if def.IsEquipment() {
				if inv.Equipped {
					tag = " **[Đang mặc]**"
					actionLabel = "Tháo"
				} else {
					actionLabel = "Trang bị"
				}
			}
			extra := ""
			includeOption := true
			switch mode {
			case "sell":
				if inv.Equipped {
					extra = " *(đang mặc — không thể bán)*"
					includeOption = false
				} else {
					q := sellQty
					if q == 0 || q > inv.Quantity {
						q = inv.Quantity
					}
					actionLabel = fmt.Sprintf("Bán x%d +%dg", q, def.SellPrice*int64(q))
					extra = fmt.Sprintf(" *(bán: %dg/cái)*", def.SellPrice)
				}
			case "salvage":
				if def.IsEquipment() && !inv.Equipped {
					actionLabel = "Phân giải"
				} else if inv.Equipped {
					extra = " *(đang mặc — tháo trước khi phân giải)*"
					includeOption = false
				} else {
					extra = " *(không thể phân giải)*"
					includeOption = false
				}
			}

			qtyStr := ""
			if inv.Quantity > 1 || def.Stackable {
				qtyStr = fmt.Sprintf(" `x%d`", inv.Quantity)
			}

			lines = append(lines, fmt.Sprintf(
				"**%d.** %s%s%s — %s%s",
				idx+1, FormatInventoryItemTitle(def, inv), qtyStr, tag, FormatInventoryItemStats(def, inv), extra,
			))

			if !includeOption {
				continue
			}

			optLabel := fmt.Sprintf("[%s] %s", actionLabel, def.Name)
			if inv.UpgradeLevel > 0 {
				optLabel += fmt.Sprintf(" +%d", inv.UpgradeLevel)
			}
			if inv.Quantity > 1 {
				optLabel = fmt.Sprintf("%s (x%d)", optLabel, inv.Quantity)
			}
			options = append(options, discordgo.SelectMenuOption{
				Label:       truncateRune(optLabel, 95),
				Value:       fmt.Sprintf("%d", inv.ID),
				Description: truncateRune(FormatInventoryItemStats(def, inv), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
			})
		}
	}

	modeBanner := "Chế độ: **Dùng / Trang bị**"
	placeholder := "Chọn vật phẩm để dùng / trang bị / tháo..."
	if mode == "sell" {
		qtyLabel := fmt.Sprintf("x%d", sellQty)
		if sellQty == 0 {
			qtyLabel = "Tất cả stack"
		}
		modeBanner = fmt.Sprintf("Chế độ: **💰 Bán đồ (%s mỗi lần chọn)** — không bán được đồ đang mặc", qtyLabel)
		placeholder = fmt.Sprintf("Chọn vật phẩm để bán lấy vàng (%s)...", qtyLabel)
	} else if mode == "salvage" {
		modeBanner = "Chế độ: **♻️ Phân giải trang bị** — đổi đồ thừa thành Đá Cường Hóa / Tinh Hoa"
		placeholder = "Chọn trang bị chưa mặc để phân giải..."
	}

	desc := modeBanner + "\n\n" + strings.Join(lines, "\n")
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🎒 Túi Đồ — %s", p.Name),
		Description: desc,
		Color:       ColorPrimary,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Trang %d/%d • Tổng %d mục • 💰 %d Vàng", page, totalPages, len(items), p.Gold),
		},
	}

	var components []discordgo.MessageComponent
	if len(options) > 0 {
		selIDParts := []string{"rpg", "inv", mode, userID, fmt.Sprintf("%d", page)}
		if mode == "sell" {
			selIDParts = append(selIDParts, fmt.Sprintf("%d", sellQty))
		}
		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID(selIDParts...),
					Placeholder: placeholder,
					Options:     options,
				},
			},
		})
	}

	components = append(components, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Dùng / Mặc",
				Style:    modeButtonStyle(mode == "use"),
				Emoji:    &discordgo.ComponentEmoji{Name: "🎒"},
				CustomID: interactions.BuildCustomID("rpg", "inv", "mode", userID, "use", fmt.Sprintf("%d", page)),
			},
			discordgo.Button{
				Label:    "Bán (Gold)",
				Style:    modeButtonStyle(mode == "sell"),
				Emoji:    &discordgo.ComponentEmoji{Name: "💰"},
				CustomID: interactions.BuildCustomID("rpg", "inv", "mode", userID, "sell", fmt.Sprintf("%d", page), fmt.Sprintf("%d", sellQty)),
			},
			discordgo.Button{
				Label:    "Phân giải",
				Style:    modeButtonStyle(mode == "salvage"),
				Emoji:    &discordgo.ComponentEmoji{Name: "♻️"},
				CustomID: interactions.BuildCustomID("rpg", "inv", "mode", userID, "salvage", fmt.Sprintf("%d", page)),
			},
		},
	})

	if mode == "sell" {
		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Bán x1",
					Style:    modeButtonStyle(sellQty == 1),
					CustomID: interactions.BuildCustomID("rpg", "inv", "sellqty", userID, "1", fmt.Sprintf("%d", page)),
				},
				discordgo.Button{
					Label:    "Bán x5",
					Style:    modeButtonStyle(sellQty == 5),
					CustomID: interactions.BuildCustomID("rpg", "inv", "sellqty", userID, "5", fmt.Sprintf("%d", page)),
				},
				discordgo.Button{
					Label:    "Bán hết stack",
					Style:    modeButtonStyle(sellQty == 0),
					CustomID: interactions.BuildCustomID("rpg", "inv", "sellqty", userID, "0", fmt.Sprintf("%d", page)),
				},
			},
		})
	}

	if totalPages > 1 {
		extra := mode
		if mode == "sell" {
			extra = fmt.Sprintf("sell:%d", sellQty)
		}
		components = append(components, paginationRowWithExtra("inv", userID, extra, page, totalPages))
	}

	return embed, components
}

func modeButtonStyle(active bool) discordgo.ButtonStyle {
	if active {
		return discordgo.SuccessButton
	}
	return discordgo.SecondaryButton
}

// ShopView renders a paginated shop embed with buy Select Menu and pagination buttons.
func ShopView(
	userID string,
	p *storage.Player,
	catalog []model.ItemDef,
	page int,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	return ShopViewWithQty(userID, p, catalog, page, 1, notice)
}

// ShopViewWithQty renders a paginated shop embed supporting bulk buy quantities (1, 5, 10) for stackable items.
func ShopViewWithQty(
	userID string,
	p *storage.Player,
	catalog []model.ItemDef,
	page int,
	qty int,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	if qty != 5 && qty != 10 {
		qty = 1
	}
	totalPages := max(1, (len(catalog)+ShopPageSize-1)/ShopPageSize)
	page = clamp(page, 1, totalPages)

	start := (page - 1) * ShopPageSize
	end := min(len(catalog), start+ShopPageSize)

	var lines []string
	var options []discordgo.SelectMenuOption

	for idx := start; idx < end; idx++ {
		item := catalog[idx]
		lvlNote := ""
		if item.MinLevel > 1 {
			lvlNote = fmt.Sprintf(" *(Lv.%d+)*", item.MinLevel)
		}
		buyQty := qty
		if !item.Stackable {
			buyQty = 1
		}
		totalPrice := item.BuyPrice * int64(buyQty)
		priceLabel := fmt.Sprintf("💰 **%d Vàng**", item.BuyPrice)
		if buyQty > 1 {
			priceLabel = fmt.Sprintf("💰 **%d Vàng** *(x%d = %d)*", item.BuyPrice, buyQty, totalPrice)
		}
		lines = append(lines, fmt.Sprintf(
			"**%d.** %s **%s**%s — %s\n└ %s",
			idx+1, item.Emoji, item.Name, lvlNote, priceLabel, FormatItemSummary(item),
		))

		options = append(options, discordgo.SelectMenuOption{
			Label:       truncateRune(fmt.Sprintf("%s (x%d) — %d Vàng", item.Name, buyQty, totalPrice), 95),
			Value:       item.ID,
			Description: truncateRune(FormatItemSummary(item), 95),
			Emoji:       &discordgo.ComponentEmoji{Name: item.Emoji},
		})
	}

	header := fmt.Sprintf("💰 **Số dư của bạn:** `%d Vàng` • Cấp độ: `Lv.%d` • Số lượng mua: **`x%d`**", p.Gold, p.Level, qty)
	if notice != "" {
		header = fmt.Sprintf("> %s\n\n%s", notice, header)
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🏪 Cửa Hàng RPG",
		Description: header + "\n\n" + strings.Join(lines, "\n"),
		Color:       ColorGold,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Trang %d/%d • Chọn x1/x5/x10 bên dưới (chỉ áp dụng vật phẩm cộng dồn)", page, totalPages),
		},
	}

	var components []discordgo.MessageComponent
	if len(options) > 0 {
		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "shop", "buy", userID, fmt.Sprintf("%d", page), fmt.Sprintf("%d", qty)),
					Placeholder: fmt.Sprintf("Chọn vật phẩm để mua (x%d)...", qty),
					Options:     options,
				},
			},
		})
	}
	components = append(components, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Mua x1",
				Style:    modeButtonStyle(qty == 1),
				CustomID: interactions.BuildCustomID("rpg", "shop", "qty", userID, "1", fmt.Sprintf("%d", page)),
			},
			discordgo.Button{
				Label:    "Mua x5",
				Style:    modeButtonStyle(qty == 5),
				CustomID: interactions.BuildCustomID("rpg", "shop", "qty", userID, "5", fmt.Sprintf("%d", page)),
			},
			discordgo.Button{
				Label:    "Mua x10",
				Style:    modeButtonStyle(qty == 10),
				CustomID: interactions.BuildCustomID("rpg", "shop", "qty", userID, "10", fmt.Sprintf("%d", page)),
			},
		},
	})
	if totalPages > 1 {
		components = append(components, paginationRowWithExtra("shop", userID, fmt.Sprintf("%d", qty), page, totalPages))
	}

	return embed, components
}

// DailyEmbed renders the /daily claim reward embed.
func DailyEmbed(p *storage.Player, eval engine.DailyEvaluation) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Title: "📅 Điểm Danh Hàng Ngày Thành Công!",
		Description: fmt.Sprintf(
			"Chúc mừng **%s** đã nhận thưởng điểm danh ngày thứ **%d** liên tiếp! 🔥",
			p.Name, eval.NewStreak,
		),
		Color: ColorGold,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "💰 Vàng nhận được", Value: fmt.Sprintf("+`%d Vàng` (Tổng: `%d`)", eval.Gold, p.Gold), Inline: true},
			{Name: "⚡ Stamina hồi phục", Value: fmt.Sprintf("+`%d` (`%d/%d`)", eval.Stamina, p.Stamina, p.MaxStamina), Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Quay lại vào ngày mai (UTC) để duy trì streak và tăng thưởng!",
		},
	}
}

// FormatItemSummary returns a compact stat/effect description for an item.
func FormatItemSummary(item model.ItemDef) string {
	var parts []string
	if item.HealHP > 0 {
		parts = append(parts, fmt.Sprintf("+%d HP", item.HealHP))
	}
	if item.HealMP > 0 {
		parts = append(parts, fmt.Sprintf("+%d MP", item.HealMP))
	}
	if item.RestoreStamina > 0 {
		parts = append(parts, fmt.Sprintf("+%d Stamina", item.RestoreStamina))
	}
	if item.BonusATK > 0 {
		parts = append(parts, fmt.Sprintf("+%d ATK", item.BonusATK))
	}
	if item.BonusDEF > 0 {
		parts = append(parts, fmt.Sprintf("+%d DEF", item.BonusDEF))
	}
	if item.BonusHP > 0 {
		parts = append(parts, fmt.Sprintf("+%d HP", item.BonusHP))
	}
	if item.BonusMP > 0 {
		parts = append(parts, fmt.Sprintf("+%d MP", item.BonusMP))
	}
	if item.BonusCrit > 0 {
		parts = append(parts, fmt.Sprintf("+%.0f%% CRIT", item.BonusCrit*100))
	}
	if len(parts) == 0 {
		return item.Description
	}
	return strings.Join(parts, ", ")
}

func paginationRow(scope, userID string, page, totalPages int) discordgo.ActionsRow {
	return paginationRowWithExtra(scope, userID, "", page, totalPages)
}

func paginationRowWithExtra(scope, userID, extra string, page, totalPages int) discordgo.ActionsRow {
	prevPage := max(1, page-1)
	nextPage := min(totalPages, page+1)
	prevParts := []string{"rpg", scope, "page", userID, "prev", fmt.Sprintf("%d", prevPage)}
	nextParts := []string{"rpg", scope, "page", userID, "next", fmt.Sprintf("%d", nextPage)}
	if extra != "" {
		prevParts = append(prevParts, extra)
		nextParts = append(nextParts, extra)
	}
	return discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Trước",
				Style:    discordgo.SecondaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "◀️"},
				CustomID: interactions.BuildCustomID(prevParts...),
				Disabled: page <= 1,
			},
			discordgo.Button{
				Label:    fmt.Sprintf("Trang %d/%d", page, totalPages),
				Style:    discordgo.SecondaryButton,
				CustomID: interactions.BuildCustomID("rpg", scope, "noop", userID),
				Disabled: true,
			},
			discordgo.Button{
				Label:    "Sau",
				Style:    discordgo.SecondaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "▶️"},
				CustomID: interactions.BuildCustomID(nextParts...),
				Disabled: page >= totalPages,
			},
		},
	}
}

func formatBonusInt(bonus int) string {
	if bonus <= 0 {
		return ""
	}
	return fmt.Sprintf(" *(+%d)*", bonus)
}

func formatBonusPct(bonus float64) string {
	if bonus <= 0 {
		return ""
	}
	return fmt.Sprintf(" *(+%.1f%%)*", bonus*100)
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func formatEffectsLine(effects []model.ActiveEffect) string {
	if len(effects) == 0 {
		return ""
	}
	parts := make([]string, 0, len(effects))
	for _, ef := range effects {
		parts = append(parts, fmt.Sprintf("%s%d", model.StatusEffectEmoji(ef.Type), ef.Turns))
	}
	return "\n" + strings.Join(parts, " ")
}

// TruncateRune truncates s to at most maxRunes Unicode code points (appending ellipsis when cut).
func TruncateRune(s string, maxRunes int) string {
	return truncateRune(s, maxRunes)
}

func truncateRune(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}
