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

const (
	guildCreateCost   int64 = 200
	guildRaidCooldown       = 60 * time.Minute
	guildRaidTTL            = 20 * time.Minute
)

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
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "kick",
					Description: "[Chủ hội] Đuổi một thành viên khỏi Guild",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionUser, Name: "member", Description: "Thành viên cần đuổi", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "transfer",
					Description: "[Chủ hội] Chuyển quyền chủ hội cho thành viên khác",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionUser, Name: "member", Description: "Chủ hội mới", Required: true},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "upgrade",
					Description: "[Chủ hội] Tiêu Quỹ hội để tăng EXP/Cấp độ Guild",
					Options: []*discordgo.ApplicationCommandOption{
						{Type: discordgo.ApplicationCommandOptionInteger, Name: "amount", Description: "Số vàng quỹ muốn dùng (10 vàng = 5 EXP)", Required: true},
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
			case "create":
				name, desc := "", ""
				for _, o := range subOpt.Options {
					if o.Name == "name" {
						name = o.StringValue()
					} else if o.Name == "description" {
						desc = o.StringValue()
					}
				}
				name = strings.TrimSpace(name)
				desc = strings.TrimSpace(desc)
				if nLen := len([]rune(name)); nLen < 2 || nLen > 32 {
					h.respondEphemeral(s, i, "Tên Guild phải từ **2 đến 32 ký tự**!")
					return
				}
				if len([]rune(desc)) > 200 {
					h.respondEphemeral(s, i, "Mô tả Guild tối đa **200 ký tự**!")
					return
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
				} else if g.Level >= 10 {
					msg += "\n*(Guild đã đạt cấp tối đa Lv.10 — vàng đã được cộng vào Quỹ.)*"
				}
				h.respondEphemeral(s, i, msg)

			case "raid":
				g, err := h.store.GetPlayerGuild(ctx, user.ID)
				if errors.Is(err, storage.ErrNotInGuild) {
					h.respondEphemeral(s, i, "Bạn cần gia nhập một Guild để đi Phụ Bản Tổ Đội!")
					return
				}
				if err != nil {
					h.respondEphemeral(s, i, "Không thể tải thông tin Guild.")
					return
				}
				boss, _, remaining, err := h.startOrGetGuildRaid(ctx, g.ID, g.Level)
				if err != nil {
					h.respondEphemeral(s, i, "Không thể khởi tạo Phụ Bản Tổ Đội.")
					return
				}
				if remaining > 0 {
					h.respondEphemeral(s, i, fmt.Sprintf("⏳ Guild **%s** vừa mở Phụ Bản Tổ Đội gần đây! Chờ **%s** nữa để triệu hồi Boss tiếp theo.", g.Name, formatRemainingDuration(remaining)))
					return
				}
				embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), fmt.Sprintf("Phụ bản tổ đội của Guild **%s**!", g.Name))
				h.respondEmbed(s, i, embed, comps)

			case "kick":
				var target *discordgo.User
				for _, o := range subOpt.Options {
					if o.Name == "member" {
						target = o.UserValue(s)
					}
				}
				if target == nil {
					h.respondEphemeral(s, i, "Vui lòng chọn thành viên hợp lệ.")
					return
				}
				if err := h.store.KickGuildMember(ctx, user.ID, target.ID); err != nil {
					switch {
					case errors.Is(err, storage.ErrNotGuildLeader):
						h.respondEphemeral(s, i, "Chỉ chủ hội mới có quyền đuổi thành viên!")
					case errors.Is(err, storage.ErrCannotKickLeader):
						h.respondEphemeral(s, i, "Không thể đuổi chủ hội!")
					default:
						h.respondEphemeral(s, i, "Thành viên không thuộc Guild của bạn.")
					}
					return
				}
				h.respondEphemeral(s, i, fmt.Sprintf("👢 Đã đuổi <@%s> khỏi Guild.", target.ID))

			case "transfer":
				var target *discordgo.User
				for _, o := range subOpt.Options {
					if o.Name == "member" {
						target = o.UserValue(s)
					}
				}
				if target == nil {
					h.respondEphemeral(s, i, "Vui lòng chọn thành viên hợp lệ.")
					return
				}
				if err := h.store.TransferGuildLeader(ctx, user.ID, target.ID); err != nil {
					if errors.Is(err, storage.ErrNotGuildLeader) {
						h.respondEphemeral(s, i, "Chỉ chủ hội hiện tại mới có quyền chuyển nhượng!")
						return
					}
					h.respondEphemeral(s, i, "Không thể chuyển chủ hội (người nhận phải cùng Guild).")
					return
				}
				h.respondEphemeral(s, i, fmt.Sprintf("👑 Đã chuyển quyền chủ hội cho <@%s>!", target.ID))

			case "upgrade":
				var amount int64
				for _, o := range subOpt.Options {
					if o.Name == "amount" {
						amount = o.IntValue()
					}
				}
				if amount < 10 {
					h.respondEphemeral(s, i, "Số vàng quỹ tối thiểu là **10 Vàng**.")
					return
				}
				gainedExp := amount / 2
				g, lvls, err := h.store.SpendGuildFund(ctx, user.ID, amount, gainedExp)
				if err != nil {
					switch {
					case errors.Is(err, storage.ErrNotGuildLeader):
						h.respondEphemeral(s, i, "Chỉ chủ hội mới có quyền dùng Quỹ Guild!")
					case errors.Is(err, storage.ErrGuildMaxLevel):
						h.respondEphemeral(s, i, "Guild đã đạt **Lv.10 (tối đa)** — không thể nâng cấp thêm!")
					case errors.Is(err, storage.ErrInsufficientGold):
						h.respondEphemeral(s, i, "Quỹ Guild không đủ vàng!")
					default:
						h.respondEphemeral(s, i, "❌ "+err.Error())
					}
					return
				}
				msg := fmt.Sprintf("🏰 Đã dùng **%d Quỹ** → **+%d EXP Guild** (Quỹ còn: `%d`, Lv.%d).", amount, gainedExp, g.Fund, g.Level)
				if lvls > 0 {
					msg += fmt.Sprintf("\n🎉 **Guild đã thăng cấp lên Lv.%d**!", g.Level)
				}
				h.respondEphemeral(s, i, msg)
			}
		},
	}
}

func (h *RPGHandler) startOrGetGuildRaid(
	ctx context.Context,
	guildID int64,
	guildLevel int,
) (boss *engine.WorldBossState, created bool, remaining time.Duration, err error) {
	now := h.now().UTC()

	h.socialMu.RLock()
	existing := h.guildBosses[guildID]
	h.socialMu.RUnlock()
	if existing != nil {
		snap := existing.Snapshot()
		if snap.Active && now.Before(snap.ExpiresAt) {
			return existing, false, 0, nil
		}
	}

	cdKey := fmt.Sprintf("guild:%d", guildID)
	rem, acquired, err := h.store.TryAcquireCooldown(ctx, cdKey, "guild_raid", guildRaidCooldown, now)
	if err != nil {
		return nil, false, 0, err
	}
	if !acquired {
		// Another member may have just spawned an active raid concurrently.
		h.socialMu.RLock()
		existing = h.guildBosses[guildID]
		h.socialMu.RUnlock()
		if existing != nil {
			snap := existing.Snapshot()
			if snap.Active && now.Before(snap.ExpiresAt) {
				return existing, false, 0, nil
			}
		}
		return nil, false, rem, nil
	}

	newBoss := engine.NewWorldBoss(guildID, guildLevel, guildRaidTTL, h.rng)
	newBoss.SetNow(h.now)
	newBoss.SpawnedAt = now
	newBoss.ExpiresAt = now.Add(guildRaidTTL)
	h.socialMu.Lock()
	h.guildBosses[guildID] = newBoss
	h.socialMu.Unlock()
	return newBoss, true, 0, nil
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
	if boss == nil || boss.ID != bossID || !boss.Snapshot().Active {
		h.respondEphemeral(s, i, "⌛ Phụ bản này không thuộc Guild bạn hoặc đã kết thúc.")
		return
	}

	player, stats, _, err := h.loadProfile(ctx, user.ID)
	if err != nil {
		h.respondEphemeral(s, i, "Lỗi tải thông tin nhân vật.")
		return
	}

	if rem, ok := h.cooldowns.TryAcquire(user.ID, "guildboss_hit", worldBossHitCooldown); !ok {
		h.respondEphemeral(s, i, fmt.Sprintf("⏳ Chờ **%s** trước khi tấn công tiếp!", formatRemainingDuration(rem)))
		return
	}

	res, err := boss.Attack(player, stats, action == "skill", h.rng)
	if err != nil {
		h.cooldowns.Reset(user.ID, "guildboss_hit")
		if errors.Is(err, engine.ErrBossSkillOnCooldown) {
			h.respondEphemeral(s, i, "⏳ "+err.Error())
		} else {
			h.respondEphemeral(s, i, "⌛ "+err.Error())
		}
		return
	}

	if res.Defeated {
		if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseDeferredMessageUpdate,
		}); err != nil {
			h.log.Error("guild boss: failed to defer defeat update", "error", err)
		}
		note := h.distributeBossRewards(ctx, boss)
		embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), note)
		if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Embeds:     &[]*discordgo.MessageEmbed{embed},
			Components: &comps,
		}); err != nil {
			h.log.Error("guild boss: failed to edit defeat message", "error", err)
		}
		return
	}

	note := fmt.Sprintf("⚔️ **%s** gây **%d** sát thương lên Boss Guild!", player.Name, res.Damage)
	embed, comps := ui.WorldBossView(boss.Snapshot(), boss.TopContributors(), note)
	h.updateMessage(s, i, embed, comps)
}
