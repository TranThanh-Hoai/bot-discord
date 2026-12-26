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

func (h *RPGHandler) cmdPet() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "pet",
			Description: "Sưu tầm, mua và trang bị Pet đồng hành tăng chỉ số thụ động",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			embed, comps, err := h.renderPetView(ctx, user.ID, "")
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			if err != nil {
				h.respondEphemeral(s, i, "Không thể mở chuồng Pet lúc này.")
				return
			}
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handlePetInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:pet:<buy|equip>:<userID>
	if len(parts) < 4 || parts[3] != user.ID || len(data.Values) == 0 {
		h.respondEphemeral(s, i, "Đây không phải bảng Pet của bạn!")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	petID := data.Values[0]
	def, ok := model.GetPet(petID)
	if !ok {
		h.respondEphemeral(s, i, "Pet không tồn tại.")
		return
	}

	notice := ""
	switch parts[2] {
	case "buy":
		pet, newGold, err := h.store.BuyPetTx(ctx, user.ID, def.ID, def.Name, def.CostGold)
		if errors.Is(err, storage.ErrInsufficientGold) {
			notice = fmt.Sprintf("❌ Cần **%d Vàng** để nhận nuôi %s **%s**!", def.CostGold, def.Emoji, def.Name)
		} else if err != nil {
			notice = "❌ " + err.Error()
		} else {
			notice = fmt.Sprintf("🎉 Đã nhận nuôi %s **%s** (Lv.%d)! Còn `%d Vàng`.", def.Emoji, pet.Name, pet.Level, newGold)
		}
	case "equip":
		if _, active := h.sessions.GetByUser(user.ID); active {
			notice = "❌ Không thể đổi Pet đồng hành khi đang ở giữa trận chiến!"
			break
		}
		if err := h.store.EquipPet(ctx, user.ID, def.ID); err != nil {
			notice = "❌ Bạn chưa sở hữu Pet này!"
		} else {
			notice = fmt.Sprintf("🐾 Đã dẫn theo %s **%s** đồng hành!", def.Emoji, def.Name)
		}
	}

	embed, comps, err := h.renderPetView(ctx, user.ID, notice)
	if err == nil {
		h.updateMessage(s, i, embed, comps)
	}
}

func (h *RPGHandler) renderPetView(ctx context.Context, userID, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	player, err := h.store.GetPlayer(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	ownedList, _ := h.store.GetPlayerPets(ctx, userID)
	owned := make(map[string]storage.PlayerPet, len(ownedList))
	for _, pp := range ownedList {
		owned[pp.PetID] = pp
	}

	var lines []string
	var buyOpts []discordgo.SelectMenuOption
	var equipOpts []discordgo.SelectMenuOption
	for _, def := range model.AllPets() {
		if pp, ok := owned[def.ID]; ok {
			tag := ""
			if pp.Active {
				tag = " **[Đang đồng hành]**"
			}
			stats := def.StatsAtLevel(pp.Level)
			lines = append(lines, fmt.Sprintf("%s **%s** `Lv.%d` (%d/%d EXP)%s — %s",
				def.Emoji, def.Name, pp.Level, pp.Exp, model.PetExpToNextLevel(pp.Level), tag, stats.Summary()))
			equipOpts = append(equipOpts, discordgo.SelectMenuOption{
				Label:       fmt.Sprintf("%s (Lv.%d)", def.Name, pp.Level),
				Value:       def.ID,
				Description: stats.Summary(),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
			})
		} else {
			stats := def.StatsAtLevel(1)
			lines = append(lines, fmt.Sprintf("%s **%s** — 💰 `%d Vàng` *(Lv.1: %s)*\n└ %s",
				def.Emoji, def.Name, def.CostGold, stats.Summary(), def.Description))
			buyOpts = append(buyOpts, discordgo.SelectMenuOption{
				Label:       fmt.Sprintf("Mua %s — %d Vàng", def.Name, def.CostGold),
				Value:       def.ID,
				Description: stats.Summary(),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
			})
		}
	}

	desc := fmt.Sprintf("💰 **Số dư:** `%d Vàng` • Pet đang đồng hành tự nhận EXP sau mỗi trận `/hunt` & `/dungeon`!\n\n%s",
		player.Gold, strings.Join(lines, "\n"))
	if notice != "" {
		desc = fmt.Sprintf("> %s\n\n%s", notice, desc)
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("🐾 Pet Đồng Hành — %s", player.Name),
		Description: desc,
		Color:       ui.ColorPrimary,
	}

	var comps []discordgo.MessageComponent
	if len(equipOpts) > 0 {
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "pet", "equip", userID),
					Placeholder: "Chọn Pet dẫn theo...",
					Options:     equipOpts,
				},
			},
		})
	}
	if len(buyOpts) > 0 {
		comps = append(comps, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    interactions.BuildCustomID("rpg", "pet", "buy", userID),
					Placeholder: "Nhận nuôi Pet mới...",
					Options:     buyOpts,
				},
			},
		})
	}
	return embed, comps, nil
}
