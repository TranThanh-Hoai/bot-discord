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

func (h *RPGHandler) cmdTrade() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "trade",
			Description: "Giao dịch vàng và vật phẩm an toàn (xác nhận 2 chiều)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "user",
					Description: "Người chơi muốn giao dịch",
					Required:    true,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			caller := interactionUser(i)
			if caller == nil {
				return
			}
			var target *discordgo.User
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "user" {
					target = opt.UserValue(s)
				}
			}
			if target == nil || target.Bot || target.ID == caller.ID {
				h.respondEphemeral(s, i, "Vui lòng chọn một người chơi hợp lệ khác bạn.")
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			pA, err := h.store.GetPlayer(ctx, caller.ID)
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Bạn chưa có nhân vật! Dùng `/start` trước.")
				return
			}
			pB, err := h.store.GetPlayer(ctx, target.ID)
			if errors.Is(err, storage.ErrNotFound) {
				h.respondEphemeral(s, i, "Người chơi kia chưa có nhân vật RPG!")
				return
			}

			trade := engine.NewTradeState(pA.UserID, pA.Name, pB.UserID, pB.Name)
			h.socialMu.Lock()
			h.trades[trade.ID] = trade
			h.socialMu.Unlock()

			embed, comps := h.renderTrade(ctx, trade, "")
			h.respondEmbed(s, i, embed, comps)
			if msg, err := s.InteractionResponse(i.Interaction); err == nil && msg != nil {
				trade.SetMessage(msg.ChannelID, msg.ID)
			}
		},
	}
}

func (h *RPGHandler) handleTradeInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:trade:<action>:<tradeID>
	if len(parts) < 4 {
		return
	}
	action := parts[2]
	tradeID := parts[3]

	h.socialMu.RLock()
	trade, ok := h.trades[tradeID]
	h.socialMu.RUnlock()
	if !ok || trade.IsExpired(h.now(), socialSessionTTL) {
		h.socialMu.Lock()
		delete(h.trades, tradeID)
		h.socialMu.Unlock()
		h.respondEphemeral(s, i, "⌛ Phiên giao dịch đã hết hạn hoặc kết thúc.")
		return
	}

	snap := trade.Snapshot()
	if user.ID != snap.UserA && user.ID != snap.UserB {
		h.respondEphemeral(s, i, "Bạn không tham gia giao dịch này!")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	switch action {
	case "gold":
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: interactions.BuildCustomID("rpg", "trade", "goldmodal", tradeID),
				Title:    "Đặt số vàng giao dịch",
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    "gold_amount",
								Label:       "Số vàng muốn đưa (số nguyên >= 0)",
								Style:       discordgo.TextInputShort,
								Placeholder: "Ví dụ: 100",
								Required:    true,
								MinLength:   1,
								MaxLength:   10,
							},
						},
					},
				},
			},
		})
	case "items":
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
			label := fmt.Sprintf("%s (x%d)", def.Name, it.Quantity)
			if it.UpgradeLevel > 0 {
				label = fmt.Sprintf("%s +%d", def.Name, it.UpgradeLevel)
			}
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       ui.TruncateRune(label, 95),
				Value:       fmt.Sprintf("%d", it.ID),
				Description: ui.TruncateRune(ui.FormatInventoryItemStats(def, it), 95),
				Emoji:       &discordgo.ComponentEmoji{Name: def.Emoji},
			})
		}
		if len(opts) == 0 {
			h.respondEphemeral(s, i, "Bạn không có vật phẩm chưa trang bị nào để giao dịch.")
			return
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: "Chọn vật phẩm để **thêm hoặc gỡ khỏi** giao dịch (sau đó quay lại bấm **Xác nhận** trên tin nhắn giao dịch):",
				Flags:   discordgo.MessageFlagsEphemeral,
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.SelectMenu{
								MenuType:    discordgo.StringSelectMenu,
								CustomID:    interactions.BuildCustomID("rpg", "trade", "pickitem", tradeID),
								Placeholder: "Chọn vật phẩm...",
								Options:     opts,
							},
						},
					},
				},
			},
		})
	case "pickitem":
		vals := i.MessageComponentData().Values
		if len(vals) == 0 {
			return
		}
		invID, err := strconv.ParseInt(vals[0], 10, 64)
		if err != nil {
			h.respondEphemeral(s, i, "Vật phẩm không hợp lệ.")
			return
		}
		if err := trade.ToggleItem(user.ID, invID); err != nil {
			h.respondEphemeral(s, i, "❌ "+err.Error())
			return
		}
		embed, comps := h.renderTrade(ctx, trade, "Đã cập nhật vật phẩm — vui lòng xác nhận lại!")
		if h.editTradeMessage(s, trade, embed, comps) {
			_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseUpdateMessage,
				Data: &discordgo.InteractionResponseData{
					Content:    "✅ Đã cập nhật vật phẩm trên bảng giao dịch chính!",
					Components: []discordgo.MessageComponent{},
				},
			})
		} else {
			h.respondEmbed(s, i, embed, comps)
		}
	case "confirm":
		both, err := trade.Confirm(user.ID)
		if err != nil {
			h.respondEphemeral(s, i, "❌ "+err.Error())
			return
		}
		notice := ""
		if both {
			st := trade.Snapshot()
			if err := h.store.ExecuteTradeTx(ctx, st.UserA, st.UserB, st.GoldA, st.GoldB, st.ItemsA, st.ItemsB); err != nil {
				trade.AbortExecution()
				h.respondEphemeral(s, i, "❌ Giao dịch thất bại (đã hủy xác nhận để an toàn): "+err.Error())
				embed, comps := h.renderTrade(ctx, trade, "⚠️ Giao dịch lỗi — hai bên vui lòng kiểm tra lại và xác nhận lại!")
				h.editTradeMessage(s, trade, embed, comps)
				return
			}
			trade.MarkDone()
			h.socialMu.Lock()
			delete(h.trades, tradeID)
			h.socialMu.Unlock()
			if pA, err := h.store.GetPlayer(ctx, st.UserA); err == nil {
				h.recordAchievementEvent(ctx, st.UserA, model.AchEventGold, int(pA.Gold), true)
			}
			if pB, err := h.store.GetPlayer(ctx, st.UserB); err == nil {
				h.recordAchievementEvent(ctx, st.UserB, model.AchEventGold, int(pB.Gold), true)
			}
		} else {
			notice = "Đã ghi nhận xác nhận — đang chờ bên còn lại!"
		}
		embed, comps := h.renderTrade(ctx, trade, notice)
		h.updateMessage(s, i, embed, comps)
	case "cancel":
		if err := trade.Cancel(); err != nil {
			h.respondEphemeral(s, i, "❌ "+err.Error())
			return
		}
		h.socialMu.Lock()
		delete(h.trades, tradeID)
		h.socialMu.Unlock()
		embed, comps := h.renderTrade(ctx, trade, "❌ Giao dịch đã bị hủy.")
		for idx := range comps {
			if row, ok := comps[idx].(discordgo.ActionsRow); ok {
				for j := range row.Components {
					if b, ok := row.Components[j].(discordgo.Button); ok {
						b.Disabled = true
						row.Components[j] = b
					}
				}
				comps[idx] = row
			}
		}
		h.updateMessage(s, i, embed, comps)
	}
}

func (h *RPGHandler) handleTradeGoldModal(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.ModalSubmitData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:trade:goldmodal:<tradeID>
	if len(parts) != 4 {
		return
	}
	tradeID := parts[3]

	h.socialMu.RLock()
	trade, ok := h.trades[tradeID]
	h.socialMu.RUnlock()
	if !ok || trade.IsExpired(h.now(), socialSessionTTL) {
		h.socialMu.Lock()
		delete(h.trades, tradeID)
		h.socialMu.Unlock()
		h.respondEphemeral(s, i, "⌛ Phiên giao dịch đã hết hạn.")
		return
	}

	raw := extractModalTextInput(data.Components, "gold_amount")
	amt, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || amt < 0 {
		h.respondEphemeral(s, i, "Số vàng không hợp lệ (cần số nguyên >= 0).")
		return
	}
	if err := trade.SetGold(user.ID, amt); err != nil {
		h.respondEphemeral(s, i, "❌ "+err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()
	embed, comps := h.renderTrade(ctx, trade, fmt.Sprintf("Đã đặt **%d Vàng** — vui lòng xác nhận lại!", amt))
	if h.editTradeMessage(s, trade, embed, comps) {
		h.respondEphemeral(s, i, fmt.Sprintf("✅ Đã cập nhật số vàng giao dịch thành **%d Vàng**!", amt))
	} else {
		h.respondEmbed(s, i, embed, comps)
	}
}

func (h *RPGHandler) editTradeMessage(s *discordgo.Session, trade *engine.TradeState, embed *discordgo.MessageEmbed, comps []discordgo.MessageComponent) bool {
	if s == nil || trade == nil {
		return false
	}
	chID, msgID := trade.GetMessage()
	if chID == "" || msgID == "" {
		return false
	}
	_, err := s.ChannelMessageEditComplex(&discordgo.MessageEdit{
		Channel:    chID,
		ID:         msgID,
		Embeds:     &[]*discordgo.MessageEmbed{embed},
		Components: &comps,
	})
	if err != nil {
		h.log.Warn("trade: failed to edit canonical message", "channel_id", chID, "message_id", msgID, "error", err)
		return false
	}
	return true
}

func (h *RPGHandler) renderTrade(ctx context.Context, trade *engine.TradeState, notice string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	snap := trade.Snapshot()
	labelItems := func(userID string, ids []int64) []string {
		var out []string
		for _, id := range ids {
			it, err := h.store.GetInventoryItem(ctx, userID, id)
			if err != nil {
				continue
			}
			def, ok := model.GetItem(it.ItemID)
			if !ok {
				continue
			}
			out = append(out, fmt.Sprintf("%s x%d", ui.FormatInventoryItemTitle(def, *it), it.Quantity))
		}
		return out
	}
	return ui.TradeView(snap, labelItems(snap.UserA, snap.ItemsA), labelItems(snap.UserB, snap.ItemsB), notice)
}
