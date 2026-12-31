# PROCESS.md — Theo Dõi Tiến Độ Triển Khai

- **Branch hiện tại:** `main`
- **Giai đoạn đang thực hiện:** Đã hoàn thành toàn bộ Giai đoạn 1 → 5.5
- **Cập nhật gần nhất:** 2026-12-31

---

## Tổng quan tiến độ
| Giai đoạn | Tên giai đoạn | Trạng thái |
|---|---|---|
| Giai đoạn 1 | Nền tảng kỹ thuật (Core Infrastructure) | ✅ Hoàn thành |
| Giai đoạn 2 | MVP chơi được ngay (Core RPG Loop) | ✅ Hoàn thành |
| Giai đoạn 3 | Chiều sâu RPG (Progression & Build) | ✅ Hoàn thành |
| Giai đoạn 4 | Tương tác cộng đồng (Multiplayer & Social) | ✅ Hoàn thành |
| Giai đoạn 4.5 | Polish, Vá lỗ hổng & Merge `main` | ✅ Hoàn thành |
| Giai đoạn 5 | Endgame & Giữ chân người chơi | ✅ Hoàn thành |
| Giai đoạn 5.5 | Vá lỗ hổng Endgame, Nâng cấp Market & Merge `main` | ✅ Hoàn thành |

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
- [x] Hệ thống độ hiếm trang bị (`Common` → `Legendary`) & dòng chỉ số phụ ngẫu nhiên lưu trong `metadata_json`.
- [x] Lệnh `/upgrade` (cường hóa trang bị `+1`..`+10`, Đá Cường Hóa, Bùa Bảo Vệ, transaction atomic).
- [x] Hệ thống 4 kỹ năng/Class mở khóa theo level (cooldown + MP) & hiệu ứng trạng thái (`Stun`, `Poison`, `Burn`, `Shield`, `Lifesteal`).
- [x] Lệnh `/dungeon` (leo tháp nhiều tầng: quái → chọn buff Roguelike → Boss tầng, lưu kỷ lục `tower_floor`).
- [x] Lệnh `/quest` (nhiệm vụ ngày/tuần tự động cập nhật tiến độ) & hồi phục Stamina thụ động theo thời gian.

### Giai đoạn 4 — Tương Tác Cộng Đồng
- [x] Lệnh `/duel @user` (PvP theo lượt với nút Chấp nhận / Từ chối, lưu `duel_wins`/`duel_losses`).
- [x] Sự kiện World Boss (`/boss status|spawn` + scheduler tự động qua `RPG_BOSS_CHANNEL_ID`, chia thưởng theo damage + last hit).
- [x] Lệnh `/trade @user` (giao dịch vàng/vật phẩm an toàn 2 chiều, tự reset xác nhận khi sửa đề nghị, swap atomic).
- [x] Lệnh `/leaderboard` (xếp hạng Level, Lực chiến, Vàng, Tầng Tháp kèm Select Menu đổi tiêu chí).
- [x] Hệ thống Guild (`/guild create|info|list|join|leave|donate|raid`) với quỹ hội, buff chung và phụ bản tổ đội.

---

### Giai đoạn 4.5 — Polish & Vá Lỗ Hổng Gameplay
- [x] Bán đồ (`SellItemTx`) & phân giải trang bị thừa (`SalvageItemTx`) trong `/inventory`.
- [x] Tạm khóa `/boss spawn` thủ công để chống farm.
- [x] Thêm lệnh `/help`, mua nhanh `x1/x5/x10` tại `/shop`, chọn `zone` trong `/hunt`.
- [x] Bổ sung `/guild kick`, `/guild transfer`, `/guild upgrade` (tiêu quỹ hội đổi EXP).
- [x] Dọn dẹp RAM định kỳ cho `duels`/`trades`/`guildBosses` hết hạn & fix race `trade.MarkDone()`.
- [x] Cập nhật `README.md`, `PLAN.md`, `PROCESS.md`, `AGENT.md` + test `rpg_phase45_test.go`.

---

### Giai đoạn 5 — Endgame & Giữ Chân Người Chơi
- [x] Migration v4 (`subclass`, `active_title`, `active_pet_id`, `market_listings`, `player_achievements`, `player_pets`).
- [x] Chế tạo (`/craft`), tái rèn substats (`/reforge`), chuyển chức Lv.10+ (`/advance` + 8 subclass & kỹ năng độc quyền).
- [x] Sàn giao dịch bất đồng bộ (`/market browse|list|buy|mine|cancel`) thuế 5%, atomic chống dupe, giữ nguyên `upgrade_level`/`rarity`/`metadata_json`.
- [x] Thành tựu & danh hiệu (`/achievement`), Pet đồng hành (`/pet`) tự lên cấp và cộng chỉ số thụ động vào `EffectiveStats`.
- [x] Bộ test tích hợp `rpg_phase5_test.go`.

### Giai đoạn 5.5 — Vá Lỗ Hổng Endgame, Nâng Cấp Market & Merge `main`
- [x] Persistent cooldown (`cooldown_repo.go`) chặn farm vô hạn `/guild raid` (60 phút/Guild, bền vững qua restart).
- [x] Tự động hoàn trả vật phẩm cho đơn `/market` quá hạn 7 ngày (`ExpireMarketListingsTx`) + tự gộp stack vật phẩm xếp chồng.
- [x] Hỗ trợ treo bán theo số lượng (`quantity`) trong `/market list`, lọc `rarity`/tìm kiếm `search`/sắp xếp `sort` và Select Menu mua nhanh trong `/market browse`.
- [x] Sửa thông báo `/boss status` bỏ gợi ý `/boss spawn`, thêm đếm ngược tới đợt World Boss tiếp theo.
- [x] Bổ sung test `rpg_phase55_test.go`, cập nhật tài liệu và merge `feat/rpg-phase-5` về `main`.

---

## Nhật ký thay đổi (Changelog)
- **2026-12-31 (`feat/job-search-upgrade` → `main`):** Nâng cấp toàn diện Trợ lý Tìm việc IT & Hạ tầng Bot:
  - **Sửa lỗi & Tối ưu nền tảng:** Sửa lỗi `/scan query:...` làm bẩn SQLite khiến đợt quét ngày bỏ sót tin; tách bộ lọc từ khóa cấp cao (`senior`, `lead`, `manager`) chỉ xét trên tiêu đề khi thiếu từ khóa `intern/fresher` để không loại nhầm JD có mentor Senior; giữ trạng thái chờ thử lại khi AI lỗi mạng/429 thay vì đẩy fallback chưa kiểm duyệt; bổ sung `JobStore` đọc SQLite WAL (`data/jobs.db`, tự import dữ liệu cũ) trực tiếp từ Go không khóa chờ `/scan`; chuyển `Registry.RegisterAll` sang `ApplicationCommandBulkOverwrite` và thêm cooldown cho `/job scan`.
  - **Độ sâu dữ liệu & Nguồn tin:** Chạy song song các bộ thu thập RSS & Search API bằng `ThreadPoolExecutor`; thêm nguồn GitHub Issues `awesome-jobs/vietnam` (`sources/github_jobs.py`); thêm `enricher.py` bóc tách JSON-LD `schema.org/JobPosting` & HTML (lương, công ty, hình thức làm việc, hạn nộp), chặn URL trang danh mục, lọc tin hết hạn và chống trùng chéo đa nền tảng theo fingerprint (`company + role + city`).
  - **Khóa khu vực & Ổn định AI:** Thêm bộ lọc 3 lớp chặn tin nước ngoài và giới hạn mặc định tại **Việt Nam — TP.HCM, Tây Ninh, Long An cũ (+ Remote VN)** trong `filters.py`, `config.py`, `summarizer.py` và `job_repo.go`; đổi model Gemini mặc định sang `gemini-flash-lite-latest` kèm tự động failover khi gặp lỗi `404`/`429`/`503`/timeout.
  - **UI/UX Discord & Cá nhân hóa:** Xây dựng `JobHandler` (`/job list|scan|saved|subscribe|stats` + tương thích ngược `/jobs`, `/scan`, `/stats`) với Select Menu lọc Stack/Cấp bậc/Khu vực, phân trang, nút `⭐ Lưu tin`, `📨 Đã Apply`, `📝 Ghi chú` (Modal), `🚫 Báo hết hạn`, `🤖 Gợi ý CV & PV` (AI Mentor phân tích CV theo JD), gom báo cáo hằng ngày vào Discord Thread kèm tag/DM theo đăng ký cá nhân, và tích hợp tab hướng dẫn Tìm việc vào `/help`.
- **2026-12-26 (Polish & Bug Fixes):** Rà soát và xử lý toàn bộ lỗi vặt/UX trước khi vận hành thực tế — inject clock `WorldBossState.SetNow` (sửa `TestPhase55GuildRaidPersistentCooldown` fail theo ngày), thêm cooldown 18s & hỗ trợ kỹ năng Subclass cho nút `Kỹ năng` World Boss/Guild Raid, dùng `DeferredMessageUpdate` khi hạ Boss tránh timeout 3s, loại bỏ `/boss spawn` đã khóa khỏi autocomplete, kiểm tra Boss/Player trước khi trừ cooldown 6s, thêm `FormatInventoryItemPlainTitle` + `TruncateRune` loại bỏ Markdown thô trong Select Menu (`/market`, `/reforge`), thêm `TradeState.Cancel()` chặn race hủy/xác nhận đồng thời, phân biệt `Forfeited` ở `/duel` để KO nhanh 1–2 lượt vẫn nhận thưởng, giảm giá chế `protection_scroll` (2 Đá CH + 20g < 120g shop), thêm nhiệm vụ `daily_duel_1`, chặn đốt Quỹ/EXP vô ích ở Guild Lv.10 & giới hạn độ dài tên/mô tả Guild, hiển thị thông báo mở khóa Thành tựu (kèm chain `ach_rich_2000`), thêm bán nhanh `x1/x5/hết stack` ở `/inventory`, hiện cấp & chỉ số Pet trên `/profile`, sửa tiêu đề kết thúc `/dungeon`, thêm cảnh báo >25 món ở `/upgrade`, khóa nút `/start` sau khi tạo nhân vật, bổ sung chặn session chiến đấu ở `/craft`, `/reforge`, `/advance`, `/market list`, `/pet equip`, và thêm bộ test hồi quy `rpg_polish_fix_test.go`.
- **2026-12-25 (`fix/rpg-audit-polish` → `main`):** Kiểm toán & xử lý dứt điểm 11 lỗi toàn hệ thống — deep clone battle snapshot (`/hunt`), phân quyền kỹ năng Subclass (`GetSkillForBuild`), trừ nguyên liệu nhiều stack & gộp stack khi `/trade`, khóa thực thi đồng thời & sửa 1 embed duy nhất ở `/trade`, chống farm `/duel` (chặn đầu hàng sớm + cooldown thưởng 10 phút/cặp) & hỗ trợ chọn đủ bộ kỹ năng + Subclass trong PvP, áp dụng buff Guild `+EXP%` + đồng bộ buff Pet/Guild khi lên cấp/tháo đồ/`/leaderboard` (+ hiển thị Danh hiệu), giữ nguyên tiến độ hồi Stamina ở `/dungeon` + lưu HP/MP khi rút lui + hồi Stamina trước `/daily`, đồng bộ thành tựu & Pet EXP ở mọi nguồn thưởng, giới hạn 4096 ký tự `/reforge` & lọc đồ không phân giải được ở `/inventory`, kèm bộ test hồi quy `rpg_audit_fix_test.go`.
- **2026-12-25 (`feat/rpg-phase-5` → `main`):** Hoàn tất Giai đoạn 5.5 — persistent cooldown chặn farm `/guild raid`, hoàn trả đơn `/market` quá hạn, tách số lượng bán, lọc/tìm/sắp xếp & mua nhanh trên `/market browse`, sửa UX đếm ngược `/boss status`, bổ sung `rpg_phase55_test.go` và merge về `main`.
- **2026-12-25 (`feat/rpg-phase-5`):** Hoàn tất Giai đoạn 5 (5A/5B/5C) — migration v4, `/craft`, `/reforge`, `/advance`, `/market`, `/achievement`, `/pet`, tích hợp `/profile` & battle rewards kèm kiểm thử tích hợp.
- **2026-12-25 (`feat/rpg-phase-4` → `main`):** Hoàn tất Giai đoạn 4.5 — bổ sung bán/phân giải `/inventory`, tạm khóa `/boss spawn`, thêm `/help`, mua nhiều `/shop`, lọc khu vực `/hunt`, quản trị/tiêu quỹ `/guild`, cleanup RAM TTL & fix race `TradeState`, cập nhật toàn bộ tài liệu và lên kế hoạch Phase 5.
- **2026-12-24 (`feat/rpg-phase-4`):** Hoàn tất Giai đoạn 4 — migration v3 (`duel_wins`/`duel_losses`, `guilds`, `guild_members`), `social_repo.go`, multiplayer engine (`DuelState`, `WorldBossState`, `TradeState`, `CombatPower`, `GuildBuff`), UI Phase 4, và 5 lệnh cộng đồng (`/duel`, `/boss`, `/trade`, `/leaderboard`, `/guild`) kèm world boss scheduler & test tích hợp.
- **2026-12-24 (`feat/rpg-phase-3`):** Hoàn tất Giai đoạn 3 — migration v2 (`tower_floor`, `stamina_updated_at`, `player_quests`), độ hiếm + substats (`metadata_json`), 4 kỹ năng/Class + status effects (`Stun`/`Poison`/`Burn`/`Shield`/`Lifesteal`), hồi phục Stamina thụ động, và 3 lệnh `/upgrade`, `/dungeon`, `/quest`.
- **2026-12-24 (`feat/rpg-phase-2`):** Hoàn tất Giai đoạn 2 — xây dựng domain models (`model`), combat/progression engine (`engine`), inventory repository (`inventory_repo.go`), UI Embed/Component builders (`ui`), và 6 lệnh RPG tương tác (`/start`, `/profile`, `/hunt`, `/inventory`, `/shop`, `/daily`) tích hợp vào `Bot` kèm unit/integration/concurrency tests.
- **2026-12-23 (`feat/rpg-phase-1`):** Hoàn tất Giai đoạn 1 — cài đặt SQLite storage + migration v1 + Player CRUD, Interaction Router (Button/Select/Modal), Cooldown Manager, Session Manager, wiring vào `Bot`, kiểm thử unit test và khởi tạo `AGENT.md`, `PLAN.md`, `PROCESS.md`.
