package commands

import (
	"bot-discord/internal/rpg/ui"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdHelp() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "help",
			Description: "Xem hướng dẫn chơi RPG và bộ công cụ tìm việc Intern/Fresher IT",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "topic",
					Description: "Chuyên mục muốn xem",
					Required:    false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "🎮 Game Nhập Vai (RPG)", Value: "rpg"},
						{Name: "💼 Tìm Việc Intern/Fresher IT (/job)", Value: "jobs"},
					},
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			topic := "rpg"
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "topic" {
					topic = opt.StringValue()
				}
			}
			embed, comps := buildHelpView(topic)
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleHelpInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	vals := i.MessageComponentData().Values
	topic := "rpg"
	if len(vals) > 0 {
		topic = vals[0]
	}
	embed, comps := buildHelpView(topic)
	h.updateMessage(s, i, embed, comps)
}

func buildHelpView(topic string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					CustomID:    "rpg:help:tab",
					Placeholder: "📖 Chọn chuyên mục hướng dẫn...",
					Options: []discordgo.SelectMenuOption{
						{
							Label:       "🎮 Hướng dẫn Game Nhập Vai (RPG)",
							Value:       "rpg",
							Description: "Các lệnh nhân vật, săn quái, leo tháp, rèn đồ, chợ & Guild",
							Default:     topic != "jobs",
						},
						{
							Label:       "💼 Trợ lý Tìm Việc Intern/Fresher IT (/job)",
							Value:       "jobs",
							Description: "Lọc việc làm, Lưu/Đã Apply, Đăng ký thông báo & AI Gợi ý CV",
							Default:     topic == "jobs",
						},
					},
				},
			},
		},
	}

	if topic == "jobs" {
		embed := &discordgo.MessageEmbed{
			Title:       "💼 Hướng Dẫn Tìm Việc Intern / Fresher IT",
			Description: "Thu thập tự động từ **RSS, GitHub Awesome Jobs VN & Search API**, bóc tách trang JD thật và chấm điểm bằng **AI**.",
			Color:       0x2ECC71,
			Fields: []*discordgo.MessageEmbedField{
				{
					Name: "🔎 Duyệt & Quét Tin Tuyển Dụng",
					Value: "• `/job list [stack] [level] [location] [keyword]` *(hoặc `/jobs`)* — Mở bảng lọc tương tác theo Tech Stack, Cấp bậc, Khu vực & phân trang.\n" +
						"• `/job scan [query] [dry_run]` *(hoặc `/scan`)* — Quét tin mới ngay lập tức (có cooldown bảo vệ quota).\n" +
						"• `/job stats` *(hoặc `/stats`)* — Xem thống kê nguồn tin, số người đăng ký & lịch báo cáo tự động.",
					Inline: false,
				},
				{
					Name: "⭐ Sổ Tay Ứng Tuyển & Trợ Lý AI",
					Value: "• `/job saved [status]` — Xem danh sách tin bạn đã **⭐ Lưu tin** hoặc **📨 Đã Apply** kèm **📝 Ghi chú** cá nhân.\n" +
						"• **Nút `🤖 Gợi ý CV & PV`** *(trên mỗi thẻ việc làm)* — So khớp hồ sơ của bạn với JD, gợi ý 3 điểm cần sửa trong CV & 3 câu hỏi phỏng vấn dễ gặp.\n" +
						"• **Nút `🚫 Báo hết hạn`** — Ẩn tin rác/hết hạn khỏi danh sách của bạn (đủ 2 người báo sẽ ẩn toàn server).",
					Inline: false,
				},
				{
					Name: "🔔 Đăng Ký Thông Báo Tự Động",
					Value: "• `/job subscribe [stacks] [levels] [locations] [min_score] [dm]` — Lưu hồ sơ kỹ năng/CV & nhận thông báo tự động (qua Thread hằng ngày hoặc DM riêng) khi có tin khớp điểm cao!",
					Inline: false,
				},
			},
			Footer: &discordgo.MessageEmbedFooter{
				Text: "Mẹo: Cập nhật sẵn tóm tắt CV trong /job subscribe để bấm '🤖 Gợi ý CV & PV' chỉ với 1 cú click!",
			},
		}
		return embed, comps
	}

	embed := &discordgo.MessageEmbed{
		Title:       "📖 Hướng Dẫn Discord RPG Bot",
		Description: "Khởi đầu bằng `/start` → xem chỉ số `/profile` → đi săn `/hunt` → mua sắm `/shop` & quản lý `/inventory`!",
		Color:       ui.ColorPrimary,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name: "🎮 Lệnh Cơ Bản",
				Value: "• `/start` — Tạo nhân vật (Warrior, Mage, Assassin, Archer)\n" +
					"• `/profile [@user]` — Xem hồ sơ, thanh HP/MP/EXP/Stamina & trang bị\n" +
					"• `/daily` — Điểm danh hàng ngày (UTC) nhận Vàng & Stamina theo streak\n" +
					"• `/hunt [zone]` — Săn quái theo lượt (chọn khu vực hoặc tự động theo cấp)\n" +
					"• `/inventory` — Dùng / Trang bị / **Bán** / **Phân giải** vật phẩm\n" +
					"• `/shop` — Mua vật phẩm bằng Vàng (hỗ trợ mua nhanh `x1`, `x5`, `x10`)",
				Inline: false,
			},
			{
				Name: "⚔️ Tiến Trình & Endgame",
				Value: "• `/upgrade` — Cường hóa trang bị (`+1` → `+10`) bằng Đá Cường Hóa & Bùa Bảo Vệ\n" +
					"• `/craft` — Chế tạo trang bị & vật phẩm hiếm từ Tinh Hoa Cổ Đại\n" +
					"• `/reforge` — Tái rèn (reroll) dòng chỉ số phụ cho trang bị Uncommon+\n" +
					"• `/advance` — Chuyển chức nâng cao (Lv.10+) mở khóa kỹ năng độc quyền\n" +
					"• `/dungeon` — Leo Tháp Cổ Đại (Quái → Buff Roguelike → Boss tầng)\n" +
					"• `/quest` — Nhiệm vụ ngày / tuần nhận thưởng tự động\n" +
					"• `/achievement` — Thành tựu & đeo Danh hiệu trên `/profile`\n" +
					"• `/pet` — Sưu tầm, mua & trang bị Pet đồng hành",
				Inline: false,
			},
			{
				Name: "🌐 Cộng Đồng & Tổ Đội",
				Value: "• `/duel @user` — Thách đấu PvP theo lượt\n" +
					"• `/boss status` — Xem & đánh World Boss *(tự động xuất hiện theo lịch)*\n" +
					"• `/trade @user` — Giao dịch vàng/vật phẩm an toàn (xác nhận 2 chiều)\n" +
					"• `/market browse|list|buy|mine|cancel` — Sàn giao dịch bất đồng bộ (thuế 5%)\n" +
					"• `/leaderboard` — Bảng xếp hạng Level, Lực chiến, Vàng, Tầng Tháp\n" +
					"• `/guild create|info|list|join|leave|donate|raid|kick|transfer|upgrade` — Quản trị hội & phụ bản tổ đội\n" +
					"• `/job list|scan|saved|subscribe|stats` — Trợ lý tìm việc Intern/Fresher IT *(chọn menu bên dưới để xem chi tiết)*",
				Inline: false,
			},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: "Mẹo: Phân giải trang bị thừa trong /inventory để thu thập Đá Cường Hóa và Tinh Hoa Cổ Đại!",
		},
	}
	return embed, comps
}
