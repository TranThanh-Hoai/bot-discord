# AGENT.md — Quick Context Guide

> Tài liệu tóm tắt siêu gọn giúp AI nắm bắt dự án trong 30 giây. Xem chi tiết lộ trình tại `PLAN.md` và tiến độ hiện tại tại `PROCESS.md`.

## 1. Project Overview
- **Mục tiêu:** Discord RPG Bot viết bằng Go (tập trung phát triển hệ thống game RPG; **bỏ qua** module thông báo việc làm cũ trừ khi user yêu cầu cụ thể).
- **Tech Stack:** Go (`go.mod`), `github.com/bwmarrin/discordgo` v0.28.1, SQLite pure-Go (`modernc.org/sqlite` — không cần CGO), `log/slog`, `godotenv`.
- **Entrypoint:** `cmd/bot/main.go` → `internal/bot/bot.go`.

## 2. Directory Map
```text
cmd/bot/main.go               # Boot config, logger, bot lifecycle & graceful shutdown
internal/
  bot/bot.go                  # Wire Discord session, Store, Router, Cooldown, Session, Registry
  config/config.go            # Load env (.env): DISCORD_TOKEN, DISCORD_GUILD_ID, RPG_DB_PATH...
  handlers/
    ready.go                  # OnReady event
    interaction.go            # Dispatch Slash Commands, Message Components (Button/Select), Modals
  commands/
    registry.go               # Slash command registry (/ping + các lệnh RPG qua Register)
    ping.go                   # Lệnh /ping cơ bản
    rpg_handler.go            # RPGHandler gom Slash commands & đăng ký Interaction Router
    rpg_start.go              # /start (chọn Class bằng Select Menu + Modal đặt tên)
    rpg_profile.go            # /profile (Embed hồ sơ, thanh HP/MP/EXP/Stamina, trang bị)
    rpg_hunt.go               # /hunt (chiến đấu theo lượt bằng Button trong Session WithLock)
    rpg_inventory.go          # /inventory (túi đồ phân trang, dùng consumable / trang bị-tháo)
    rpg_shop.go               # /shop (cửa hàng phân trang, mua hàng atomic)
    rpg_daily.go              # /daily (điểm danh hàng ngày theo UTC + streak)
    rpg_upgrade.go            # /upgrade (cường hóa trang bị +1..+10, Đá & Bùa Bảo Vệ)
    rpg_dungeon.go            # /dungeon (leo tháp: quái → buff Roguelike → Boss tầng)
    rpg_quest.go              # /quest (nhiệm vụ ngày/tuần & nhận thưởng)
    rpg_duel.go               # /duel @user (PvP theo lượt)
    rpg_boss.go               # /boss (World Boss toàn server + scheduler tự động)
    rpg_trade.go              # /trade @user (giao dịch 2 chiều an toàn)
    rpg_leaderboard.go        # /leaderboard (Level, Power, Gold, Tower)
    rpg_guild.go              # /guild (lập hội, quỹ, buff chung, raid, kick/transfer/upgrade)
    rpg_help.go               # /help (hướng dẫn chơi & tổng hợp lệnh RPG)
    rpg_craft.go              # /craft (chế tạo trang bị từ nguyên liệu)
    rpg_reforge.go            # /reforge (reroll substats trang bị Uncommon+)
    rpg_advance.go            # /advance (chuyển chức Lv.10+, 8 subclass)
    rpg_market.go             # /market (sàn giao dịch bất đồng bộ, thuế 5%)
    rpg_achievement.go        # /achievement (thành tựu & danh hiệu)
    rpg_pet.go                # /pet (sưu tầm, lên cấp & buff thụ động)
  interactions/
    router.go                 # Router cho Button/SelectMenu/Modal (exact & longest-prefix match)
  storage/
    sqlite.go                 # Kết nối SQLite (WAL, FK ON, busy_timeout, MaxOpenConns=1)
    migrations.go             # Versioned SQL migrations (v1 base, v2 phase3, v3 phase4, v4 phase5)
    player_repo.go            # Model Player & CRUD cơ bản (players table)
    inventory_repo.go         # Inventory CRUD, equip/unequip theo slot, BuyItem, Upgrade/Craft/Reforge/Sell/Salvage
    quest_repo.go             # Quest progress tracking & atomic reward claim
    social_repo.go            # Duel results, atomic trade swap, leaderboard & Guild CRUD
    market_repo.go            # Sàn giao dịch bất đồng bộ (list/qty, filter/sort, buy thuế 5%, cancel, auto-expire refund)
    endgame_repo.go           # Subclass advancement, Achievements/Titles & Companion Pets CRUD
    cooldown_repo.go          # Persistent cooldowns (player_cooldowns table — Guild Raid...)
  rpg/
    model/                    # Catalog Classes, Items, Monsters & EffectiveStats
    engine/                   # Công thức EXP, EffectiveStats, Daily streak, Combat turn engine
    ui/                       # Embed, ProgressBar, Button/Select/Modal builders
    cooldown/manager.go       # Cooldown per (userID, action), thread-safe, auto-cleanup loop
    session/manager.go        # Active session per user (1 user = 1 active session), per-session lock
pkg/logger/logger.go          # Structured logger (slog)
```
*(Lưu ý: `scripts/job_search/`, `internal/services/job_search.go`, `commands/{jobs,scan,stats}.go` là module cũ không liên quan đến RPG.)*

## 3. Architecture & Conventions
- **Interaction Routing:**
  - Slash commands → `commands.Registry`.
  - Button / Select Menu / Modal → `interactions.Router`.
  - Quy ước `custom_id` dùng dấu `:` làm phân cách (`interactions.BuildCustomID` / `ParseCustomID`), tối đa 100 ký tự:
    - Ví dụ: `rpg:battle:attack:<sessionID>`, `rpg:start:class`, `rpg:shop:buy:<itemID>`.
  - Prefix match theo quy tắc **longest prefix wins**.
- **Concurrency & Anti-Exploit:**
  - Mọi hành động giới hạn tần suất đi qua `cooldown.Manager.TryAcquire(userID, action, duration)`.
  - Mọi trận đấu / luồng nhiều bước (battle, dungeon, onboarding) đi qua `session.Manager`: tạo session (`Create`), thực thi từng lượt trong `WithLock(sessionID, fn)` để chống spam click, và kết thúc bằng `End(sessionID)`.
- **Database (SQLite):**
  - Đường dẫn cấu hình qua `RPG_DB_PATH` (mặc định `data/rpg.db`). Test dùng `:memory:`.
  - Schema thay đổi **chỉ** thông qua thêm migration mới tăng dần `version` trong `internal/storage/migrations.go`.
  - Bảng hiện có (v1 → v4): `players`, `inventory_items`, `player_cooldowns`, `player_quests`, `guilds`, `guild_members`, `market_listings`, `player_achievements`, `player_pets`.
- **Coding Style:**
  - Idiomatic Go, inject dependencies qua constructor (không dùng global state).
  - Mọi package trong `internal/` phải đi kèm `*_test.go`.
  - Khi thêm/sửa tính năng, luôn cập nhật `PROCESS.md` (và `PLAN.md` nếu đổi phạm vi).

## 4. Common Commands
```powershell
go test -v ./...        # Chạy toàn bộ unit tests
go build ./cmd/bot      # Build kiểm tra lỗi biên dịch
go run ./cmd/bot        # Chạy bot (cần .env với DISCORD_TOKEN)
```
