package ui

import (
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

// DuelChallengeView renders the pending PvP challenge embed with Accept / Decline buttons.
func DuelChallengeView(d engine.DuelSnapshot) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	embed := &discordgo.MessageEmbed{
		Title: "⚔️ Lời Thách Đấu PvP!",
		Description: fmt.Sprintf(
			"**%s** (Lv.%d) thách đấu **%s** (Lv.%d)!\n\n<@%s> có muốn chấp nhận không?",
			d.Challenger.Name, d.Challenger.Level, d.Opponent.Name, d.Opponent.Level, d.Opponent.UserID,
		),
		Color: ColorWarning,
	}
	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Chấp nhận",
					Style:    discordgo.SuccessButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "✅"},
					CustomID: interactions.BuildCustomID("rpg", "duel", "accept", d.ID),
				},
				discordgo.Button{
					Label:    "Từ chối",
					Style:    discordgo.DangerButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "❌"},
					CustomID: interactions.BuildCustomID("rpg", "duel", "decline", d.ID),
				},
			},
		},
	}
	return embed, comps
}

// DuelActiveView renders an active or completed turn-based PvP duel.
func DuelActiveView(d engine.DuelSnapshot, outcomeNote string, disabled bool) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	color := ColorWarning
	title := fmt.Sprintf("⚔️ PvP Duel — Lượt %d", d.Turn)
	if d.Status == engine.DuelFinished {
		color = ColorSuccess
		title = "🏆 Trận Đấu PvP Kết Thúc!"
	} else if d.Status == engine.DuelDeclined {
		color = ColorDanger
		title = "❌ Thách Đấu Bị Từ Chối"
	}

	turnNote := ""
	if d.Status == engine.DuelActive {
		turnName := d.Challenger.Name
		if d.TurnUserID == d.Opponent.UserID {
			turnName = d.Opponent.Name
		}
		turnNote = fmt.Sprintf("🎯 Lượt của: **%s** (<@%s>)", turnName, d.TurnUserID)
	}

	formatFighter := func(f *engine.DuelFighter) string {
		shield := ""
		if f.Shield > 0 {
			shield = fmt.Sprintf("\n🛡️ Khiên: `%d`", f.Shield)
		}
		return fmt.Sprintf(
			"❤️ `%d/%d` `%s`\n💙 `%d/%d` `%s`\n⚔️ `%d` | 🛡️ `%d`%s%s",
			f.HP, f.MaxHP, ProgressBar(f.HP, f.MaxHP, 8),
			f.MP, f.MaxMP, ProgressBar(f.MP, f.MaxMP, 8),
			f.ATK, f.DEF, shield, formatEffectsLine(f.Effects),
		)
	}

	fields := []*discordgo.MessageEmbedField{
		{Name: fmt.Sprintf("🔵 %s (Lv.%d)", d.Challenger.Name, d.Challenger.Level), Value: formatFighter(d.Challenger), Inline: true},
		{Name: fmt.Sprintf("🔴 %s (Lv.%d)", d.Opponent.Name, d.Opponent.Level), Value: formatFighter(d.Opponent), Inline: true},
		{Name: "📖 Nhật ký", Value: strings.Join(d.Log, "\n")},
	}
	if outcomeNote != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: "🎁 Kết quả", Value: outcomeNote})
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: turnNote,
		Color:       color,
		Fields:      fields,
	}

	var comps []discordgo.MessageComponent
	if d.Status == engine.DuelActive && !disabled {
		activeFighter := d.Challenger
		if d.TurnUserID == d.Opponent.UserID {
			activeFighter = d.Opponent
		}
		skills := activeFighter.UnlockedSkills()
		if len(skills) > 1 {
			options := make([]discordgo.SelectMenuOption, 0, len(skills))
			for _, sk := range skills {
				cd := activeFighter.SkillCooldowns[sk.ID]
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
			comps = append(comps, discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.SelectMenu{
						MenuType:    discordgo.StringSelectMenu,
						CustomID:    interactions.BuildCustomID("rpg", "duel", "useskill", d.ID),
						Placeholder: fmt.Sprintf("Chọn kỹ năng của %s...", activeFighter.Name),
						Options:     options,
					},
				},
			})
		}
	}
	comps = append(comps, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Đánh",
				Style:    discordgo.PrimaryButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "⚔️"},
				CustomID: interactions.BuildCustomID("rpg", "duel", "attack", d.ID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    "Kỹ năng",
				Style:    discordgo.SuccessButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "✨"},
				CustomID: interactions.BuildCustomID("rpg", "duel", "skill", d.ID),
				Disabled: disabled,
			},
			discordgo.Button{
				Label:    "Đầu hàng",
				Style:    discordgo.DangerButton,
				Emoji:    &discordgo.ComponentEmoji{Name: "🏳️"},
				CustomID: interactions.BuildCustomID("rpg", "duel", "forfeit", d.ID),
				Disabled: disabled,
			},
		},
	})
	return embed, comps
}

// WorldBossView renders a global World Boss or Guild Raid Boss embed.
func WorldBossView(b engine.WorldBossSnapshot, top []engine.BossContribution, note string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	title := fmt.Sprintf("%s WORLD BOSS: %s (Lv.%d)", b.Emoji, b.Name, b.Level)
	scope := "boss"
	if b.GuildID > 0 {
		title = fmt.Sprintf("%s PHỤ BẢN GUILD: %s (Lv.%d)", b.Emoji, b.Name, b.Level)
		scope = "guildboss"
	}

	color := ColorDanger
	if !b.Active && b.HP == 0 {
		color = ColorSuccess
		title = "🏆 ĐÃ HẠ GỤC: " + b.Name
	}

	desc := fmt.Sprintf(
		"❤️ **HP:** `%d/%d` `%s`\n🛡️ **DEF:** `%d` • 💰 **Quỹ thưởng:** `%d Vàng` • ⭐ `%d EXP`",
		b.HP, b.MaxHP, ProgressBar(b.HP, b.MaxHP, 14),
		b.DEF, b.RewardGold, b.RewardExp,
	)
	if note != "" {
		desc = fmt.Sprintf("> %s\n\n%s", note, desc)
	}

	var topLines []string
	for i, c := range top {
		if i >= 5 {
			break
		}
		topLines = append(topLines, fmt.Sprintf("**#%d** %s — `%d dmg`", i+1, c.Name, c.Damage))
	}
	if len(topLines) == 0 {
		topLines = append(topLines, "_Chưa có ai tham gia tấn công!_")
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: desc,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "🏅 Top Sát Thương", Value: strings.Join(topLines, "\n"), Inline: true},
			{Name: "📖 Diễn biến", Value: strings.Join(b.Log, "\n"), Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Bấm nút bên dưới để góp sát thương • Phần thưởng chia theo tổng damage + Last Hit!",
		},
	}

	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Tấn công",
					Style:    discordgo.PrimaryButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "⚔️"},
					CustomID: interactions.BuildCustomID("rpg", scope, "attack", b.ID),
					Disabled: !b.Active,
				},
				discordgo.Button{
					Label:    "Kỹ năng",
					Style:    discordgo.SuccessButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "✨"},
					CustomID: interactions.BuildCustomID("rpg", scope, "skill", b.ID),
					Disabled: !b.Active,
				},
			},
		},
	}
	return embed, comps
}

// TradeView renders a safe two-party trade window with dual confirmations.
func TradeView(t engine.TradeSnapshot, itemLabelsA, itemLabelsB []string, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	mark := func(ok bool) string {
		if ok {
			return "✅ Đã xác nhận"
		}
		return "⏳ Chưa xác nhận"
	}
	formatOffer := func(gold int64, items []string) string {
		lines := []string{fmt.Sprintf("💰 **Vàng:** `%d`", gold)}
		if len(items) == 0 {
			lines = append(lines, "🎒 _Chưa đặt vật phẩm_")
		} else {
			lines = append(lines, "🎒 "+strings.Join(items, "\n🎒 "))
		}
		return strings.Join(lines, "\n")
	}

	desc := "Cả hai bên cùng đặt vàng/vật phẩm rồi bấm **Xác nhận**. Bất kỳ thay đổi nào sẽ tự hủy trạng thái xác nhận để chống gian lận!"
	if t.Done {
		desc = "🎉 **Giao dịch đã hoàn tất thành công!**"
	} else if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	color := ColorPrimary
	if t.Done {
		color = ColorSuccess
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🤝 Giao Dịch An Toàn (2 Chiều)",
		Description: desc,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: fmt.Sprintf("%s (%s)", t.NameA, mark(t.ConfirmA)), Value: formatOffer(t.GoldA, itemLabelsA), Inline: true},
			{Name: fmt.Sprintf("%s (%s)", t.NameB, mark(t.ConfirmB)), Value: formatOffer(t.GoldB, itemLabelsB), Inline: true},
		},
	}

	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    "Đặt vàng",
					Style:    discordgo.SecondaryButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "💰"},
					CustomID: interactions.BuildCustomID("rpg", "trade", "gold", t.ID),
					Disabled: t.Done,
				},
				discordgo.Button{
					Label:    "Thêm/bỏ đồ",
					Style:    discordgo.SecondaryButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "🎒"},
					CustomID: interactions.BuildCustomID("rpg", "trade", "items", t.ID),
					Disabled: t.Done,
				},
				discordgo.Button{
					Label:    "Xác nhận",
					Style:    discordgo.SuccessButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "✅"},
					CustomID: interactions.BuildCustomID("rpg", "trade", "confirm", t.ID),
					Disabled: t.Done,
				},
				discordgo.Button{
					Label:    "Hủy",
					Style:    discordgo.DangerButton,
					Emoji:    &discordgo.ComponentEmoji{Name: "❌"},
					CustomID: interactions.BuildCustomID("rpg", "trade", "cancel", t.ID),
					Disabled: t.Done,
				},
			},
		},
	}
	return embed, comps
}

// LeaderboardEntry represents one row on the /leaderboard embed.
type LeaderboardEntry struct {
	Name        string
	Class       string
	ActiveTitle string
	Level       int
	Gold        int64
	Power       int
	TowerFloor  int
	DuelWins    int
}

// LeaderboardView renders the server-wide leaderboard with a category switcher Select Menu.
func LeaderboardView(category string, entries []LeaderboardEntry) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	catTitle := "⭐ Cấp Độ (Level)"
	switch category {
	case "power":
		catTitle = "💪 Lực Chiến (Power)"
	case "gold":
		catTitle = "💰 Vàng (Gold)"
	case "tower":
		catTitle = "🏰 Tầng Tháp (Tower)"
	}

	medals := []string{"🥇", "🥈", "🥉"}
	var lines []string
	for i, e := range entries {
		if i >= 10 {
			break
		}
		rank := fmt.Sprintf("`#%d`", i+1)
		if i < len(medals) {
			rank = medals[i]
		}
		metric := fmt.Sprintf("Lv.%d", e.Level)
		switch category {
		case "power":
			metric = fmt.Sprintf("Power %d", e.Power)
		case "gold":
			metric = fmt.Sprintf("%d Vàng", e.Gold)
		case "tower":
			metric = fmt.Sprintf("Tầng %d", e.TowerFloor)
		}
		titleTag := ""
		if e.ActiveTitle != "" {
			titleTag = fmt.Sprintf(" *「%s」*", e.ActiveTitle)
		}
		lines = append(lines, fmt.Sprintf("%s **%s**%s (`%s`) — **%s**", rank, e.Name, titleTag, e.Class, metric))
	}
	if len(lines) == 0 {
		lines = append(lines, "_Chưa có dữ liệu xếp hạng._")
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🏆 Bảng Xếp Hạng — " + catTitle,
		Description: strings.Join(lines, "\n"),
		Color:       ColorGold,
	}

	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "leaderboard", "cat"),
					Placeholder: "Chọn tiêu chí xếp hạng...",
					Options: []discordgo.SelectMenuOption{
						{Label: "Cấp độ (Level)", Value: "level", Emoji: &discordgo.ComponentEmoji{Name: "⭐"}, Default: category == "level"},
						{Label: "Lực chiến (Power)", Value: "power", Emoji: &discordgo.ComponentEmoji{Name: "💪"}, Default: category == "power"},
						{Label: "Vàng (Gold)", Value: "gold", Emoji: &discordgo.ComponentEmoji{Name: "💰"}, Default: category == "gold"},
						{Label: "Tầng Tháp (Tower)", Value: "tower", Emoji: &discordgo.ComponentEmoji{Name: "🏰"}, Default: category == "tower"},
					},
				},
			},
		},
	}
	return embed, comps
}

// GuildInfoEmbed renders detailed guild information, passive buffs, and members.
func GuildInfoEmbed(g *storage.Guild, members []storage.GuildMember) *discordgo.MessageEmbed {
	buff := engine.GuildBuffForLevel(g.Level)
	var mLines []string
	for i, m := range members {
		if i >= 15 {
			break
		}
		crown := ""
		if m.Role == "leader" {
			crown = "👑 "
		}
		mLines = append(mLines, fmt.Sprintf("%s**%s** (Lv.%d) — Đóng góp: `%d`", crown, m.PlayerName, m.PlayerLevel, m.Contributed))
	}
	if len(mLines) == 0 {
		mLines = append(mLines, "_Chưa có thành viên._")
	}

	expLine := fmt.Sprintf("`%d/%d`", g.Exp, g.Level*200)
	if g.Level >= 10 {
		expLine = "`MAX (Lv.10)`"
	}

	return &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🏰 Hội (Guild): %s — Lv.%d", g.Name, g.Level),
		Description: g.Description,
		Color:       ColorPrimary,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:   "Thông tin hội",
				Value:  fmt.Sprintf("👥 Thành viên: `%d`\n💰 Quỹ hội: `%d Vàng`\n⭐ EXP: %s", g.MemberCount, g.Fund, expLine),
				Inline: true,
			},
			{
				Name:   "Buff chung toàn hội",
				Value:  fmt.Sprintf("⚔️ ATK: `+%.0f%%`\n🛡️ DEF: `+%.0f%%`\n⭐ EXP: `+%.0f%%`", buff.ATKPct*100, buff.DEFPct*100, buff.EXPPct*100),
				Inline: true,
			},
			{
				Name:  "Danh sách thành viên",
				Value: strings.Join(mLines, "\n"),
			},
		},
	}
}
