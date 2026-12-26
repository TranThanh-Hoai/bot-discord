package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdAdvance() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "advance",
			Description: "Chuyển chức nâng cao (mở ở Lv.10) để nhận chỉ số & kỹ năng độc quyền",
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
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			if err != nil {
				h.respondEphemeral(s, i, "Không thể tải thông tin nhân vật.")
				return
			}
			if player.Subclass != "" {
				sc, _ := model.GetSubclass(model.SubclassID(player.Subclass))
				h.respondEphemeral(s, i, fmt.Sprintf("🌟 Bạn đã chuyển chức thành **%s %s** với kỹ năng độc quyền **%s**!", sc.Emoji, sc.Name, sc.Skill.Name))
				return
			}
			if player.Level < model.SubclassAdvanceLevel {
				h.respondEphemeral(s, i, fmt.Sprintf("🔒 Cần đạt **Lv.%d** để chuyển chức (hiện bạn đang **Lv.%d**).", model.SubclassAdvanceLevel, player.Level))
				return
			}

			branches := model.SubclassesForClass(model.ClassID(player.Class))
			var fields []*discordgo.MessageEmbedField
			var buttons []discordgo.MessageComponent
			for _, sc := range branches {
				fields = append(fields, &discordgo.MessageEmbedField{
					Name: fmt.Sprintf("%s %s", sc.Emoji, sc.Name),
					Value: fmt.Sprintf("%s\n**Bonus:** `HP+%d | MP+%d | ATK+%d | DEF+%d | CRIT+%.0f%%`\n**Kỹ năng:** **%s** — %s",
						sc.Description, sc.BonusHP, sc.BonusMP, sc.BonusATK, sc.BonusDEF, sc.BonusCrit*100, sc.Skill.Name, sc.Skill.Description),
					Inline: false,
				})
				buttons = append(buttons, discordgo.Button{
					Label:    "Chọn " + sc.Name,
					Style:    discordgo.SuccessButton,
					Emoji:    &discordgo.ComponentEmoji{Name: sc.Emoji},
					CustomID: interactions.BuildCustomID("rpg", "advance", "pick", user.ID, string(sc.ID)),
				})
			}

			embed := &discordgo.MessageEmbed{
				Title:       "🌟 Thức Tỉnh Nghề Nghiệp (Chuyển Chức)",
				Description: fmt.Sprintf("Chúc mừng **%s** đạt **Lv.%d**! Chọn **1 trong 2 nhánh** bên dưới (quyết định vĩnh viễn):", player.Name, player.Level),
				Color:       ui.ColorGold,
				Fields:      fields,
			}
			h.respondEmbed(s, i, embed, []discordgo.MessageComponent{discordgo.ActionsRow{Components: buttons}})
		},
	}
}

func (h *RPGHandler) handleAdvanceInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:advance:pick:<userID>:<subclassID>
	if len(parts) < 5 || parts[2] != "pick" || parts[3] != user.ID {
		h.respondEphemeral(s, i, "Đây không phải bảng chuyển chức của bạn!")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	sc, achNotes, err := h.performAdvanceWithNotes(ctx, user.ID, model.SubclassID(parts[4]))
	if err != nil {
		h.respondEphemeral(s, i, "❌ "+err.Error())
		return
	}

	lines := []string{
		fmt.Sprintf("Bạn đã nhận toàn bộ chỉ số thưởng của **%s**:", sc.Name),
		fmt.Sprintf("`HP+%d | MP+%d | ATK+%d | DEF+%d | CRIT+%.0f%%`", sc.BonusHP, sc.BonusMP, sc.BonusATK, sc.BonusDEF, sc.BonusCrit*100),
		fmt.Sprintf("✨ Đã mở khóa kỹ năng độc quyền: **%s** (%s)", sc.Skill.Name, sc.Skill.Description),
	}
	lines = append(lines, achNotes...)

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🎉 Chuyển Chức Thành Công: %s %s!", sc.Emoji, sc.Name),
		Description: strings.Join(lines, "\n"),
		Color:       ui.ColorSuccess,
	}
	h.updateMessage(s, i, embed, nil)
}

func (h *RPGHandler) performAdvance(ctx context.Context, userID string, subclassID model.SubclassID) (model.SubclassDef, error) {
	sc, _, err := h.performAdvanceWithNotes(ctx, userID, subclassID)
	return sc, err
}

func (h *RPGHandler) performAdvanceWithNotes(ctx context.Context, userID string, subclassID model.SubclassID) (model.SubclassDef, []string, error) {
	if _, active := h.sessions.GetByUser(userID); active {
		return model.SubclassDef{}, nil, errors.New("Không thể chuyển chức khi đang trong trận chiến!")
	}
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return model.SubclassDef{}, nil, errors.New("Không tìm thấy nhân vật.")
	}
	if player.Subclass != "" {
		return model.SubclassDef{}, nil, errors.New("Bạn đã chuyển chức rồi!")
	}
	if player.Level < model.SubclassAdvanceLevel {
		return model.SubclassDef{}, nil, fmt.Errorf("Cần đạt Lv.%d để chuyển chức!", model.SubclassAdvanceLevel)
	}
	sc, ok := model.GetSubclass(subclassID)
	if !ok || sc.BaseClass != model.ClassID(player.Class) {
		return model.SubclassDef{}, nil, errors.New("Nhánh chuyển chức không phù hợp với Class của bạn!")
	}

	player.Subclass = string(sc.ID)
	if err := h.store.UpdatePlayer(ctx, player); err != nil {
		return model.SubclassDef{}, nil, err
	}
	achNotes := h.recordAchievementEventNotes(ctx, userID, model.AchEventAdvance, 1, true)
	return sc, achNotes, nil
}
