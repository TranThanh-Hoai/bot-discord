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
    registry.go               # Slash command registry (/ping, các lệnh RPG sẽ đăng ký tại đây)
    ping.go                   # Lệnh /ping cơ bản
  interactions/
    router.go                 # Router cho Button/SelectMenu/Modal (exact & longest-prefix match)
  storage/
    sqlite.go                 # Kết nối SQLite (WAL, FK ON, busy_timeout, MaxOpenConns=1)
    migrations.go             # Versioned SQL migrations (bảng schema_migrations)
    player_repo.go            # Model Player & CRUD cơ bản (players table)
  rpg/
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
  - Bảng hiện có (v1): `players`, `inventory_items`, `player_cooldowns`.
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
