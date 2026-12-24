package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const guildCreateCost int64 = 200

func (h *RPGHandler) cmdGuild() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "guild",
			Description: "Hệ thống Hội (Guild): lập hội, quỹ hội, buff chung và phụ bản tổ đội",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "create",
					Description: "Lập một Guild mới (phí 200 Vàng)",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionString, Name: "name", Description: "Tên hội", Required: true},
						{Type: discordgo.ApplicationCommandOptionString, Name: "description", Description: "Mô tả ngắn", Required: false},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "info",
					Description: "Xem thông tin Guild hiện tại của bạn",
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "list",
					Description: "Xem danh sách các Guild hàng đầu",
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "join",
					Description: "Gia nhập một Guild theo tên",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionString, Name: "name", Description: "Tên hội muốn gia nhập", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "leave",
					Description: "Rời khỏi Guild hiện tại",
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "donate",
					Description: "Đóng góp vàng vào quỹ hội để nâng cấp Buff chung",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "amount", Description: "Số vàng đóng góp", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "raid",
					Description: "Mở hoặc tham gia Phụ Bản Tổ Đội (Guild Raid Boss)",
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
			case "create":
				name, desc := "", ""
				for _, o := range subOpt.Options {
					if o.Name == "name" {
						name = o.StringValue()
					} else if o.Name == "description" {
						desc = o.StringValue()
					}
				}
				g, err := h.store.CreateGuild(ctx, user.ID, name, desc, guildCreateCost)
				if errors.Is(err, storage.ErrAlreadyInGuild) {
					h.respondEphemeral(s, i, "Bạn đã ở trong một Guild rồi! Hãy rời hội trước khi lập mới.")
					return
				}
				if errors.Is(err, storage.ErrGuildNameTaken) {
					h.respondEphemeral(s, i, "Tên Guild này đã tồn tại!")
					return
				}
				if errors.Is(err, storage.ErrInsufficientGold) {
					h.respondEphemeral(s, i, fmt.Sprintf("Cần **%d Vàng** để lập Guild mới!", guildCreateCost))
					return
				}
				if err != nil {
					h.respondEphemeral(s, i, "❌ "+err.Error())
					return
				}
				members, _ := h.store.GetGuildMembers(ctx, g.ID)
				h.respondEmbed(s, i, ui.GuildInfoEmbed(g, members), nil)

			case "info":
				g, err := h.store.GetPlayerGuild(ctx, user.ID)
				if errors.Is(err, storage.ErrNotInGuild) {
					h.respondEphemeral(s, i, "Bạn chưa tham gia Guild nào! Dùng `/guild list` hoặc `/guild create`.")
					return
				}
				if err != nil {
					h.respondEphemeral(s, i, "Không thể tải thông tin Guild.")
					return
				}
				members, _ := h.store.GetGuildMembers(ctx, g.ID)
				h.respondEmbed(s, i, ui.GuildInfoEmbed(g, members), nil)

			case "list":
				guilds, err := h.store.ListGuilds(ctx, 10)
				if err != nil || len(guilds) == 0 {
					h.respondEphemeral(s, i, "Chưa có Guild nào được thành lập. Hãy là người đầu tiên với `/guild create`!")
					return
				}
				var lines []string
				for idx, g := range guilds {
					lines = append(lines, fmt.Sprintf("**#%d %s** (Lv.%d) — 👥 `%d` • 💰 Quỹ: `%d`", idx+1, g.Name, g.Level, g.MemberCount, g.Fund))
				}
				h.respondEmbed(s, i, &discordgo.MessageEmbed{
					Title:       "🏰 Danh Sách Guild Hàng Đầu",
					Description: strings.Join(lines, "\n"),
					Color:       ui.ColorPrimary,
				}, nil)

			case "join":
				name := ""
				for _, o := range subOpt.Options {
					if o.Name == "name" {
						name = o.StringValue()
					}
				}
				g, err := h.store.GetGuildByName(ctx, name)
				if err != nil {
					h.respondEphemeral(s, i, "Không tìm thấy Guild có tên đó!")
					return
				}
				if err := h.store.JoinGuild(ctx, user.ID, g.ID); err != nil {
					if errors.Is(err, storage.ErrAlreadyInGuild) {
						h.respondEphemeral(s, i, "Bạn đang ở trong một Guild rồi!")
						return
					}
					h.respondEphemeral(s, i, "Không thể gia nhập Guild.")
					return
				}
				h.respondEphemeral(s, i, fmt.Sprintf("🎉 Chào mừng bạn gia nhập **%s**!", g.Name))

			case "leave":
				disbanded, err := h.store.LeaveGuild(ctx, user.ID)
				if errors.Is(err, storage.ErrNotInGuild) {
					h.respondEphemeral(s, i, "Bạn chưa ở trong Guild nào!")
					return
				}
				if errors.Is(err, storage.ErrGuildLeaderLeave) {
					h.respondEphemeral(s, i, "Chủ hội không thể rời khi hội còn thành viên khác!")
					return
				}
				if err != nil {
					h.respondEphemeral(s, i, "Không thể rời Guild.")
					return
				}
				if disbanded {
					h.respondEphemeral(s, i, "Bạn đã giải tán Guild (thành viên cuối cùng).")
				} else {
					h.respondEphemeral(s, i, "Bạn đã rời khỏi Guild.")
				}

			case "donate":
				var amount int64
				for _, o := range subOpt.Options {
					if o.Name == "amount" {
						amount = o.IntValue()
					}
				}
				g, lvls, err := h.store.DonateGuildFund(ctx, user.ID, amount)
				if err != nil {
					h.respondEphemeral(s, i, "❌ "+err.Error())
					return
				}
				msg := fmt.Sprintf("💰 Cảm ơn bạn đã đóng góp **%d Vàng** vào quỹ **%s** (Quỹ: `%d`, Lv.%d)!", amount, g.Name, g.Fund, g.Level)
				if lvls > 0 {
					msg += fmt.Sprintf("\n🎉 **Guild đã thăng cấp lên Lv.%d** — Buff toàn hội tăng mạnh!", g.Level)
				}
				h.respondEphemeral(s, i, msg)

			case "raid":
				g, err := h.store.GetPlayerGuild(ctx, user.ID)
				if errors.Is(err, storage.ErrNotInGuild) {
					h.respondEphemeral(s, i, "Bạn cần gia nhập một Guild để đi Phụ Bản Tổ Đội!")
					return
				}
				h.socialMu.Lock()
				boss := h.guildBosses[g.ID]
				if boss == nil || !boss.Snapshot().Active {
					boss = engine.NewWorldBoss(g.ID, g.Level, 20*time.Minute, h.rng)
					h.guildBosses[g.ID] = boss
				}
				h.socialMu.Unlock()
				embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), fmt.Sprintf("Phụ bản tổ đội của Guild **%s**!", g.Name))
				h.respondEmbed(s, i, embed, comps)
			}
		},
	}
}

func (h *RPGHandler) handleGuildBossInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	// Expected: rpg:guildboss:<attack|skill>:<bossID>
	if len(parts) != 4 {
		return
	}
	action := parts[2]
	bossID := parts[3]

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	g, err := h.store.GetPlayerGuild(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Bạn phải thuộc Guild này để tham gia Phụ Bản Tổ Đội!")
		return
	}

	h.socialMu.RLock()
	boss := h.guildBosses[g.ID]
	h.socialMu.RUnlock()
	if boss == nil || boss.ID != bossID {
		h.respondEphemeral(s, i, "⌛ Phụ bản này không thuộc Guild bạn hoặc đã kết thúc.")
		return
	}

	if rem, ok := h.cooldowns.TryAcquire(user.ID, "guildboss_hit", worldBossHitCooldown); !ok {
		h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ **%s** trước khi tấn công tiếp!", formatRemainingDuration(rem)))
		return
	}

	player, stats, _, err := h.loadProfile(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Lỗi tải thông tin nhân vật.")
		return
	}

	res, err := boss.Attack(player, stats, action == "skill", h.rng)
	if err != nil {
		h.respondEphemeral(s, i, "⌛ "+err.Error())
		return
	}

	note := fmt.Sprintf("⚔️ **%s** gây **%d** sát thương lên Boss Guild!", player.Name, res.Damage)
	if res.Defeated {
		note = h.distributeBossRewards(ctx, boss)
	}

	embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), note)
	h.updateMessage(s, i, embed, comps)
}
