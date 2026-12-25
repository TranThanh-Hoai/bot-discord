package commands

import (
	"bot-discord/internal/rpg/ui"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdHelp() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "help",
			Description: "Xem hướng dẫn chơi và danh sách toàn bộ lệnh RPG",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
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
							"• `/guild create|info|list|join|leave|donate|raid|kick|transfer|upgrade` — Quản trị hội & phụ bản tổ đội",
						Inline: false,
					},
				},
				Footer: &discordgo.MessageEmbedFooter{
					Text: "Mẹo: Phân giải trang bị thừa trong /inventory để thu thập Đá Cường Hóa và Tinh Hoa Cổ Đại!",
				},
			}
			h.respondEmbed(s, i, embed, nil)
		},
	}
}
