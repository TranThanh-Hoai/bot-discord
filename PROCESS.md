# PROCESS.md — Theo Dõi Tiến Độ Triển Khai

- **Branch hiện tại:** `feat/rpg-phase-2`
- **Giai đoạn đang thực hiện:** Giai đoạn 2 — MVP Chơi Được Ngay (Core RPG Loop)
- **Cập nhật gần nhất:** 2026-12-24

---

## Tổng quan tiến độ
| Giai đoạn | Tên giai đoạn | Trạng thái |
|---|---|---|
| Giai đoạn 1 | Nền tảng kỹ thuật (Core Infrastructure) | ✅ Hoàn thành |
| Giai đoạn 2 | MVP chơi được ngay (Core RPG Loop) | ✅ Hoàn thành |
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

### Giai đoạn 2 — MVP Chơi Được Ngay
- [x] Commit Giai đoạn 1 trên `feat/rpg-phase-1` và tách branch `feat/rpg-phase-2`.
- [x] Thiết kế model Class (`Warrior`, `Mage`, `Assassin`, `Archer`), Monster (4 khu vực), Item (tiêu hao + trang bị) trong `internal/rpg/model` + unit tests (`model_test.go`).
- [x] Triển khai công thức EXP lên cấp, sát thương vật lý/phép, chí mạng, chiến đấu theo lượt & điểm danh streak trong `internal/rpg/engine` + unit tests (`engine_test.go`).
- [x] Bổ sung `internal/storage/inventory_repo.go` (thêm/bớt/tiêu thụ vật phẩm, trang bị/tháo theo slot, mua hàng atomic) + unit tests (`inventory_repo_test.go`).
- [x] Xây dựng trình tạo Embed/Button/Select Menu/Modal trong `internal/rpg/ui` + unit tests (`ui_test.go`).
- [x] Triển khai đầy đủ 6 slash commands & luồng tương tác (`/start`, `/profile`, `/hunt`, `/inventory`, `/shop`, `/daily`) trong `internal/commands/rpg_*.go`, tích hợp vào `internal/bot/bot.go` + integration & concurrency tests (`rpg_test.go`).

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
- **2026-12-24 (`feat/rpg-phase-2`):** Hoàn tất Giai đoạn 2 — xây dựng domain models (`model`), combat/progression engine (`engine`), inventory repository (`inventory_repo.go`), UI Embed/Component builders (`ui`), và 6 lệnh RPG tương tác (`/start`, `/profile`, `/hunt`, `/inventory`, `/shop`, `/daily`) tích hợp vào `Bot` kèm unit/integration/concurrency tests.
- **2026-12-23 (`feat/rpg-phase-1`):** Hoàn tất Giai đoạn 1 — cài đặt SQLite storage + migration v1 + Player CRUD, Interaction Router (Button/Select/Modal), Cooldown Manager, Session Manager, wiring vào `Bot`, kiểm thử unit test và khởi tạo `AGENT.md`, `PLAN.md`, `PROCESS.md`.
