# bot-discord — Discord RPG Bot (Go)

Bot Discord game nhập vai (RPG) viết bằng **Go** (`discordgo`) + **SQLite** pure-Go (`modernc.org/sqlite`), tương tác mượt qua Slash Commands kết hợp **Buttons / Select Menus / Modals**.

> Xem hướng dẫn chơi chi tiết, bảng Class/Subclass, công thức, mẹo và quy tắc hệ thống tại **[GUIDE.md](GUIDE.md)**.

## Tính năng chính

- **Khởi đầu & Nhân vật:** Chọn 1 trong 4 Class (`Warrior`, `Mage`, `Assassin`, `Archer`), xem hồ sơ `/profile` trực quan với thanh HP/MP/EXP/Stamina, hồi Stamina thụ động.
- **Chiến đấu & Leo Tháp:** Săn quái theo lượt (`/hunt [zone]`), 4 kỹ năng/Class mở khóa theo cấp, hiệu ứng trạng thái (`Choáng`, `Độc`, `Thiêu đốt`, `Khiên`, `Hút máu`), leo Tháp Roguelike (`/dungeon`).
- **Trang bị & Kinh tế:** Độ hiếm 5 bậc (`Common` → `Legendary`) + substats ngẫu nhiên, cường hóa `+1..+10` (`/upgrade`), chế tạo (`/craft`), tái rèn (`/reforge`), bán & phân giải đồ (`/inventory`), mua số lượng `x1/x5/x10` (`/shop`), điểm danh streak (`/daily`), nhiệm vụ ngày/tuần (`/quest`).
- **Endgame & Cộng đồng:** Chuyển chức Lv.10+ (`/advance` — 8 subclass), Thành tựu & Danh hiệu (`/achievement`), Pet đồng hành (`/pet`), PvP theo lượt (`/duel`), World Boss tự động kèm đếm ngược (`/boss status`), giao dịch 2 chiều (`/trade`), sàn giao dịch bất đồng bộ có lọc/tìm kiếm/mua nhanh & tự hoàn trả khi hết hạn (`/market`), bảng xếp hạng (`/leaderboard`), Guild đầy đủ + cooldown chống farm Raid (`/guild`).

## Cấu trúc thư mục

- `cmd/bot/`: Entry point (`main.go`).
- `internal/bot/`: Khởi tạo Discord session, SQLite store, router, cooldown, session và background schedulers.
- `internal/commands/`: Slash commands RPG (`/help`, `/start`, `/profile`, `/hunt`, `/inventory`, `/shop`, `/daily`, `/upgrade`, `/dungeon`, `/quest`, `/duel`, `/boss`, `/trade`, `/leaderboard`, `/guild`).
- `internal/interactions/`: Router cho Button / Select Menu / Modal (exact & longest-prefix match).
- `internal/storage/`: SQLite (WAL, Foreign Keys, versioned migrations) & repositories.
- `internal/rpg/model/`: Catalog Classes, Skills, Items, Monsters, Rarity, Quests.
- `internal/rpg/engine/`: Công thức chiến đấu, tiến trình, trang bị, dungeon, multiplayer.
- `internal/rpg/ui/`: Embed, progress bar, component builders.
- `internal/rpg/cooldown/` & `internal/rpg/session/`: Chống spam click & quản lý phiên thread-safe.

## Bắt đầu nhanh

1. Tạo file `.env` từ `.env.example`:
   ```env
   DISCORD_TOKEN=your_discord_bot_token_here
   DISCORD_GUILD_ID=
   APP_ENV=development
   RPG_DB_PATH=data/rpg.db
   RPG_BOSS_CHANNEL_ID=
   RPG_BOSS_INTERVAL_MINUTES=180
   ```
2. Chạy kiểm thử & build:
   ```powershell
   go test ./...
   go build ./cmd/bot
   ```
3. Chạy bot:
   ```powershell
   go run ./cmd/bot
   ```

## Danh sách lệnh RPG

| Lệnh | Mô tả |
|---|---|
| `/help` | Hướng dẫn chơi & tổng hợp lệnh |
| `/start` | Tạo nhân vật RPG |
| `/profile [@user]` | Xem hồ sơ, chỉ số & trang bị |
| `/daily` | Điểm danh nhận Vàng & Stamina |
| `/hunt [zone]` | Săn quái theo lượt (tùy chọn khu vực) |
| `/inventory` | Dùng / Trang bị / Bán / Phân giải vật phẩm |
| `/shop` | Cửa hàng (hỗ trợ mua `x1`, `x5`, `x10`) |
| `/upgrade` | Cường hóa trang bị (`+1` → `+10`) |
| `/craft` | Chế tạo trang bị/vật phẩm hiếm từ Tinh Hoa & Đá CH |
| `/reforge` | Tái rèn (reroll) dòng chỉ số phụ cho trang bị Uncommon+ |
| `/advance` | Chuyển chức nâng cao (Lv.10+, 2 nhánh/Class) |
| `/dungeon` | Leo Tháp Cổ Đại (Roguelike + Boss tầng) |
| `/quest` | Nhiệm vụ ngày / tuần |
| `/achievement` | Thành tựu & đeo Danh hiệu trên `/profile` |
| `/pet` | Sưu tầm, mua & trang bị Pet đồng hành |
| `/duel @user` | Thách đấu PvP theo lượt |
| `/boss status` | Xem & đánh World Boss *(spawn thủ công tạm khóa)* |
| `/trade @user` | Giao dịch an toàn 2 chiều |
| `/market <subcommand>` | Sàn giao dịch bất đồng bộ (`browse` có lọc/sắp xếp/mua nhanh, `list` hỗ trợ số lượng, `buy`, `mine`, `cancel`) — thuế 5%, tự hoàn trả sau 7 ngày |
| `/leaderboard` | Bảng xếp hạng Level / Power / Gold / Tower |
| `/guild <subcommand>` | `create`, `info`, `list`, `join`, `leave`, `donate`, `raid`, `kick`, `transfer`, `upgrade` |

*(Ghi chú: Thư mục `scripts/job_search/` và các lệnh `/scan`, `/jobs`, `/stats` là module cũ được giữ nguyên.)*
