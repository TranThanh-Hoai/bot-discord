# PROCESS.md — Theo Dõi Tiến Độ Triển Khai

- **Branch hiện tại:** `feat/rpg-phase-1`
- **Giai đoạn đang thực hiện:** Giai đoạn 1 — Nền tảng kỹ thuật (Core Infrastructure)
- **Cập nhật gần nhất:** 2026-12-23

---

## Tổng quan tiến độ
| Giai đoạn | Tên giai đoạn | Trạng thái |
|---|---|---|
| Giai đoạn 1 | Nền tảng kỹ thuật (Core Infrastructure) | ✅ Hoàn thành |
| Giai đoạn 2 | MVP chơi được ngay (Core RPG Loop) | ⏳ Chưa bắt đầu |
| Giai đoạn 3 | Chiều sâu RPG (Progression & Build) | ⏳ Chưa bắt đầu |
| Giai đoạn 4 | Tương tác cộng đồng (Multiplayer & Social) | ⏳ Chưa bắt đầu |

---

## Checklist chi tiết

### Giai đoạn 1 — Core Infrastructure
- [x] Tách branch phát triển `feat/rpg-phase-1` từ `main`.
- [x] Thêm driver SQLite pure-Go (`modernc.org/sqlite`) vào `go.mod`.
- [x] Thêm cấu hình `RPG_DB_PATH` vào `internal/config/config.go` và `.env.example`.
- [x] Triển khai `internal/storage/sqlite.go` (WAL, Foreign Keys, busy timeout, single writer connection).
- [x] Triển khai versioned migrations tại `internal/storage/migrations.go` (v1: `players`, `inventory_items`, `player_cooldowns`).
- [x] Triển khai Player repository CRUD tại `internal/storage/player_repo.go` + unit tests (`sqlite_test.go`).
- [x] Triển khai `internal/interactions/router.go` hỗ trợ MessageComponent & ModalSubmit (exact + longest-prefix match) + unit tests (`router_test.go`).
- [x] Nâng cấp `internal/handlers/interaction.go` định tuyến ApplicationCommand, MessageComponent, ModalSubmit + unit tests (`interaction_test.go`).
- [x] Triển khai `internal/rpg/cooldown/manager.go` (per-user/action cooldown, thread-safe, auto-cleanup) + unit tests (`manager_test.go`).
- [x] Triển khai `internal/rpg/session/manager.go` (1 active session/user, TTL, `WithLock`, auto-cleanup) + unit tests (`manager_test.go`).
- [x] Tích hợp storage, router, cooldown, session vào `internal/bot/bot.go` (khởi động cleanup loops & graceful shutdown).
- [x] Tạo bộ tài liệu dự án: `AGENT.md`, `PLAN.md`, `PROCESS.md`.

### Giai đoạn 2 — MVP Chơi Được Ngay (Tiếp theo)
- [ ] Thiết kế model Class, Monster, Item & công thức chiến đấu (`internal/rpg/model`, `internal/rpg/engine`).
- [ ] Bổ sung `inventory_repo.go` trong `internal/storage`.
- [ ] Lệnh `/start` (Select Menu chọn Class + Modal đặt tên).
- [ ] Lệnh `/profile` (Embed chỉ số & thanh tiến độ).
- [ ] Lệnh `/hunt` (chiến đấu theo lượt bằng Button).
- [ ] Lệnh `/inventory`, `/shop`, `/daily`.

### Giai đoạn 3 — Chiều Sâu RPG
- [ ] Hệ thống độ hiếm trang bị & chỉ số phụ.
- [ ] Lệnh `/upgrade` (cường hóa trang bị).
- [ ] Hệ thống kỹ năng theo Class & hiệu ứng trạng thái.
- [ ] Lệnh `/dungeon` (leo tháp / chọn buff).
- [ ] Lệnh `/quest` & hồi phục Stamina.

### Giai đoạn 4 — Tương Tác Cộng Đồng
- [ ] Lệnh `/duel @user` (PvP).
- [ ] Sự kiện World Boss theo lịch.
- [ ] Lệnh `/trade @user` & `/leaderboard`.
- [ ] Hệ thống Guild / Party.

---

## Nhật ký thay đổi (Changelog)
- **2026-12-23 (`feat/rpg-phase-1`):** Hoàn tất Giai đoạn 1 — cài đặt SQLite storage + migration v1 + Player CRUD, Interaction Router (Button/Select/Modal), Cooldown Manager, Session Manager, wiring vào `Bot`, kiểm thử unit test và khởi tạo `AGENT.md`, `PLAN.md`, `PROCESS.md`.
