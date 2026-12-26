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

// FormatInventoryItemTitle formats an inventory item name with rarity emoji and +upgrade level.
func FormatInventoryItemTitle(def model.ItemDef, inv storage.InventoryItem) string {
	rarity := model.Rarity(inv.Rarity)
	if rarity == "" {
		rarity = def.Rarity
	}
	rInfo := model.GetRarityInfo(rarity)
	up := ""
	if inv.UpgradeLevel > 0 {
		up = fmt.Sprintf(" `+%d`", inv.UpgradeLevel)
	}
	if def.IsEquipment() {
		return fmt.Sprintf("%s %s **%s**%s", rInfo.Emoji, def.Emoji, def.Name, up)
	}
	return fmt.Sprintf("%s **%s**", def.Emoji, def.Name)
}

// FormatInventoryItemPlainTitle formats an inventory item title without Markdown syntax
// (safe for Discord Select Menu option labels).
func FormatInventoryItemPlainTitle(def model.ItemDef, inv storage.InventoryItem) string {
	rarity := model.Rarity(inv.Rarity)
	if rarity == "" {
		rarity = def.Rarity
	}
	rInfo := model.GetRarityInfo(rarity)
	up := ""
	if inv.UpgradeLevel > 0 {
		up = fmt.Sprintf(" +%d", inv.UpgradeLevel)
	}
	if def.IsEquipment() {
		return fmt.Sprintf("%s %s%s", rInfo.Emoji, def.Name, up)
	}
	return def.Name
}

// FormatInventoryItemStats formats effective bonus stats (including rarity, upgrade, substats).
func FormatInventoryItemStats(def model.ItemDef, inv storage.InventoryItem) string {
	if !def.IsEquipment() {
		return FormatItemSummary(def)
	}
	bonus := engine.ComputeItemBonus(def, inv)
	s := bonus.Summary()
	if s == "" {
		return FormatItemSummary(def)
	}
	return s
}

// UpgradeView renders the blacksmith /upgrade interface.
func UpgradeView(
	userID string,
	p *storage.Player,
	equipment []storage.InventoryItem,
	selected *storage.InventoryItem,
	stoneCount int,
	scrollCount int,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	desc := fmt.Sprintf("💰 **Vàng:** `%d` • 💎 **Đá Cường Hóa:** `%d` • 📜 **Bùa Bảo Vệ:** `%d`", p.Gold, stoneCount, scrollCount)
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	var fields []*discordgo.MessageEmbedField
	var components []discordgo.MessageComponent

	if len(equipment) == 0 {
		desc += "\n\n_Bạn chưa có trang bị nào để cường hóa. Hãy đi `/hunt` hoặc ghé `/shop`!_"
	} else {
		options := make([]discordgo.SelectMenuOption, 0, min(len(equipment), 25))
		for _, inv := range equipment {
			if len(options) >= 25 {
				break
			}
			def, ok := model.GetItem(inv.ItemID)
			if !ok {
				continue
			}
			rInfo := model.GetRarityInfo(model.Rarity(inv.Rarity))
			label := fmt.Sprintf("%s +%d (%s)", def.Name, inv.UpgradeLevel, rInfo.Name)
			options = append(options, discordgo.SelectMenuOption{
				Label:       truncateRune(label, 95),
				Value:       fmt.Sprintf("%d", inv.ID),
				Description: truncateRune(FormatInventoryItemStats(def, inv), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
				Default:     selected != nil && selected.ID == inv.ID,
			})
		}

		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "upgrade", "select", userID),
					Placeholder: "Chọn trang bị cần cường hóa...",
					Options:     options,
				},
			},
		})
	}

	if selected != nil {
		if def, ok := model.GetItem(selected.ItemID); ok {
			spec := engine.ComputeUpgradeSpec(selected.UpgradeLevel)
			curBonus := FormatInventoryItemStats(def, *selected)
			risk := "Không rớt cấp"
			if spec.DropOnFail {
				risk = "Thất bại giảm 1 cấp (trừ khi dùng Bùa)"
			}
			val := fmt.Sprintf(
				"%s\n**Chỉ số hiện tại:** %s\n",
				FormatInventoryItemTitle(def, *selected), curBonus,
			)
			if selected.UpgradeLevel >= engine.MaxUpgradeLevel {
				val += "🏆 **Đã đạt cấp cường hóa tối đa!**"
			} else {
				val += fmt.Sprintf(
					"**Lên cấp:** `+%d` → `+%d`\n**Tỉ lệ thành công:** `%.0f%%`\n**Chi phí:** `%d Vàng` + `%d Đá Cường Hóa`\n**Rủi ro:** %s",
					spec.CurrentLevel, spec.TargetLevel, spec.SuccessRate*100, spec.GoldCost, spec.StoneCost, risk,
				)
				canAfford := p.Gold >= spec.GoldCost && stoneCount >= spec.StoneCost
				canProtect := canAfford && scrollCount >= 1
				components = append(components, discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							Label:    fmt.Sprintf("Cường hóa (+%d)", spec.TargetLevel),
							Style:    discordgo.PrimaryButton,
							Emoji:    &discordgo.ComponentEmoji{Name: "🔨"},
							CustomID: interactions.BuildCustomID("rpg", "upgrade", "go", userID, fmt.Sprintf("%d", selected.ID)),
							Disabled: !canAfford,
						},
						discordgo.Button{
							Label:    "Cường hóa + Bảo Vệ",
							Style:    discordgo.SuccessButton,
							Emoji:    &discordgo.ComponentEmoji{Name: "📜"},
							CustomID: interactions.BuildCustomID("rpg", "upgrade", "protect", userID, fmt.Sprintf("%d", selected.ID)),
							Disabled: !canProtect,
						},
					},
				})
			}
			fields = append(fields, &discordgo.MessageEmbedField{
				Name:  "Trang bị đang chọn",
				Value: val,
			})
		}
	}

	footerText := "Mua Đá Cường Hóa & Bùa Bảo Vệ tại /shop • Trang bị cao cấp rơi ở /dungeon"
	if len(equipment) > 25 {
		desc += fmt.Sprintf("\n_⚠️ Hiển thị 25/%d trang bị đầu trong menu — hãy bán/phân giải bớt đồ thừa để thấy các món sau._", len(equipment))
	}

	embed := &discordgo.MessageEmbed{
		Title:       "⚒️ Lò Rèn Cường Hóa",
		Description: desc,
		Color:       ColorWarning,
		Fields:      fields,
		Footer: &discordgo.MessageEmbedFooter{
			Text: footerText,
		},
	}
	return embed, components
}

// DungeonBuffView renders the Roguelike buff selection screen between dungeon monster and boss.
func DungeonBuffView(sessionID string, ds *engine.DungeonState, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	desc := fmt.Sprintf("Bạn đã hạ gục lính gác **Tầng %d**! Hãy chọn **1 Buff Roguelike** trước khi đối đầu **Boss tầng**.", ds.Floor)
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	var fields []*discordgo.MessageEmbedField
	var buttons []discordgo.MessageComponent

	for _, buff := range ds.BuffChoices {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:   fmt.Sprintf("%s %s", buff.Emoji, buff.Name),
			Value:  buff.Description,
			Inline: true,
		})
		buttons = append(buttons, discordgo.Button{
			Label:    buff.Name,
			Style:    discordgo.SuccessButton,
			Emoji:    &discordgo.ComponentEmoji{Name: buff.Emoji},
			CustomID: interactions.BuildCustomID("rpg", "dungeon", "buff", sessionID, buff.ID),
		})
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🏰 Tháp Cổ Đại — Tầng %d (Chọn Buff)", ds.Floor),
		Description: desc,
		Color:       ColorGold,
		Fields:      fields,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("HP: %d/%d • MP: %d/%d • Buff đang giữ: %d", ds.CurrentHP, ds.BaseStats.MaxHP, ds.CurrentMP, ds.BaseStats.MaxMP, len(ds.ActiveBuffs)),
		},
	}
	components := []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: buttons},
	}
	return embed, components
}

// DungeonBattleView wraps BattleView with tower floor context and dungeon action custom_ids.
func DungeonBattleView(
	sessionID string,
	ds *engine.DungeonState,
	outcomeNote string,
	disabled bool,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	b := ds.Battle
	embed, _ := BattleView(sessionID, b, outcomeNote, disabled)
	stageLabel := "Quái Gác Cửa"
	if ds.Stage == engine.DungeonBoss {
		stageLabel = "BOSS TẦNG"
	}
	switch ds.Stage {
	case engine.DungeonCleared:
		embed.Title = fmt.Sprintf("🏆 Chinh Phục Tháp Tầng %d!", ds.Floor)
	case engine.DungeonFailed:
		if b.Status == engine.BattleFled {
			embed.Title = fmt.Sprintf("🏃 Rút Lui Khỏi Tháp Tầng %d", ds.Floor)
		} else {
			embed.Title = fmt.Sprintf("💀 Thất Bại Tại Tháp Tầng %d", ds.Floor)
		}
	default:
		embed.Title = fmt.Sprintf("🏰 Tháp Tầng %d — %s (Lượt %d)", ds.Floor, stageLabel, b.Turn)
	}
	if len(ds.ActiveBuffs) > 0 {
		names := make([]string, 0, len(ds.ActiveBuffs))
		for _, bf := range ds.ActiveBuffs {
			names = append(names, bf.Emoji+" "+bf.Name)
		}
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "✨ Buff đang kích hoạt",
			Value: strings.Join(names, " • "),
		})
	}

	skillDisabled := disabled || b.PlayerMP < b.Skill.MPCost || b.SkillCooldowns[b.Skill.ID] > 0
	var components []discordgo.MessageComponent
	if skillRow := buildSkillSelectMenu("dungeon", sessionID, b, disabled); skillRow != nil {
		components = append(components, *skillRow)
	}
	components = append(components, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Đánh",
				Style:    discordgo.PrimaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "⚔️"},
				CustomID: interactions.BuildCustomID("rpg", "dungeon", "attack", sessionID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    fmt.Sprintf("%s (%d MP)", b.Skill.Name, b.Skill.MPCost),
				Style:    discordgo.SuccessButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "✨"},
				CustomID: interactions.BuildCustomID("rpg", "dungeon", "skill", sessionID),
				Disabled: skillDisabled,
			},
			discordgo.Button{
				Label:    "Hồi máu",
				Style:    discordgo.SecondaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "🧪"},
				CustomID: interactions.BuildCustomID("rpg", "dungeon", "heal", sessionID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    "Rút lui",
				Style:    discordgo.DangerButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "🏃"},
				CustomID: interactions.BuildCustomID("rpg", "dungeon", "flee", sessionID),
				Disabled: disabled,
			},
		},
	})
	return embed, components
}

// QuestsView renders daily & weekly quests with progress bars and a claim select menu.
func QuestsView(
	userID string,
	p *storage.Player,
	progressMap map[string]storage.PlayerQuest,
	notice string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	all := model.AllQuests()
	var dailyLines, weeklyLines []string
	var claimOptions []discordgo.SelectMenuOption

	for _, q := range all {
		pq := progressMap[q.ID]
		status := "⏳"
		if pq.Claimed {
			status = "✅"
		} else if pq.Progress >= q.Target {
			status = "🎁"
			claimOptions = append(claimOptions, discordgo.SelectMenuOption{
				Label:       truncateRune(fmt.Sprintf("Nhận: %s", q.Title), 95),
				Value:       q.ID,
				Description: truncateRune(fmt.Sprintf("+%d Vàng", q.RewardGold), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: "🎁"},
			})
		}

		rewardStr := fmt.Sprintf("💰 `%d`", q.RewardGold)
		if q.RewardItemID != "" && q.RewardItemQty > 0 {
			if def, ok := model.GetItem(q.RewardItemID); ok {
				rewardStr += fmt.Sprintf(" + %s x%d", def.Emoji, q.RewardItemQty)
			}
		}

		line := fmt.Sprintf(
			"%s **%s** — `%d/%d` `%s`\n└ %s • Thưởng: %s",
			status, q.Title, pq.Progress, q.Target, ProgressBar(pq.Progress, q.Target, 8),
			q.Description, rewardStr,
		)
		if q.Period == model.QuestDaily {
			dailyLines = append(dailyLines, line)
		} else {
			weeklyLines = append(weeklyLines, line)
		}
	}

	desc := fmt.Sprintf("💰 **Vàng hiện có:** `%d` • Hoàn thành nhiệm vụ và chọn bên dưới để nhận thưởng.", p.Gold)
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	embed := &discordgo.MessageEmbed{
		Title:       "📋 Bảng Nhiệm Vụ (Ngày / Tuần)",
		Description: desc,
		Color:       ColorPrimary,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "🌞 Nhiệm Vụ Hàng Ngày (Reset 00:00 UTC)", Value: strings.Join(dailyLines, "\n")},
			{Name: "🗓️ Nhiệm Vụ Hàng Tuần (Reset Thứ 2 UTC)", Value: strings.Join(weeklyLines, "\n")},
		},
	}

	var components []discordgo.MessageComponent
	if len(claimOptions) > 0 {
		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "quest", "claim", userID),
					Placeholder: "Chọn nhiệm vụ đã hoàn thành để nhận thưởng...",
					Options:     claimOptions,
				},
			},
		})
	}
	return embed, components
}

func buildSkillSelectMenu(scope, sessionID string, b *engine.BattleState, disabled bool) *discordgo.ActionsRow {
	skills := b.UnlockedSkills()
	if len(skills) <= 1 {
		return nil
	}
	options := make([]discordgo.SelectMenuOption, 0, len(skills))
	for _, sk := range skills {
		cd := b.SkillCooldowns[sk.ID]
		label := fmt.Sprintf("%s (%d MP)", sk.Name, sk.MPCost)
		if cd > 0 {
			label = fmt.Sprintf("%s [CD:%d]", sk.Name, cd)
		}
		options = append(options, discordgo.SelectMenuOption{
			Label:       truncateRune(label, 95),
			Value:       sk.ID,
			Description: truncateRune(sk.Description, 95),
			Emoji:       &discordgo.ComponentEmoji{Name: "✨"},
		})
	}
	return &discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{
				MenuType:    discordgo.StringSelectMenu,
				CustomID:    interactions.BuildCustomID("rpg", scope, "useskill", sessionID),
				Placeholder: "Chọn kỹ năng Class để tung chiêu...",
				Options:     options,
				Disabled:    disabled,
			},
		},
	}
}
