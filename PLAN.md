# PLAN.md — Kế Hoạch Phát Triển Discord RPG Bot

Tài liệu này mô tả lộ trình phát triển tổng thể cho Discord RPG Bot từ nền tảng kỹ thuật đến các tính năng gameplay và cộng đồng.

---

## Tổng quan kiến trúc RPG
- **Ngôn ngữ & Framework:** Go + `discordgo`.
- **Database:** SQLite (`modernc.org/sqlite`, pure-Go) lưu trữ nhân vật, túi đồ, trang bị, cooldown dài hạn.
- **Tương tác UX:** Kết hợp Slash Commands để khởi tạo hành động và **Buttons / Select Menus / Modals** để chơi mượt trực tiếp trên Embed.
- **Đồng bộ & Chống gian lận:** `cooldown.Manager` + `session.Manager` (mỗi người chơi tối đa 1 phiên chiến đấu/phiêu lưu hoạt động cùng lúc, khóa theo phiên khi xử lý lượt).

---

## Giai đoạn 1 — Nền tảng kỹ thuật (Core Infrastructure)
**Mục tiêu:** Xây dựng hạ tầng lưu trữ, điều phối tương tác UI và quản lý trạng thái an toàn đồng thời.

- [x] Khởi tạo SQLite store (`internal/storage`) với WAL mode, Foreign Keys, tự động chạy versioned migrations.
- [x] Thiết kế schema ban đầu (v1): `players`, `inventory_items`, `player_cooldowns` + Player CRUD cơ bản.
- [x] Cấu hình biến môi trường `RPG_DB_PATH` trong `internal/config` và `.env.example`.
- [x] Xây dựng `interactions.Router` hỗ trợ `InteractionMessageComponent` (Button/Select Menu) và `InteractionModalSubmit` theo exact match & longest-prefix match.
- [x] Nâng cấp `internal/handlers/interaction.go` định tuyến đủ 3 loại interaction.
- [x] Xây dựng `internal/rpg/cooldown` (per-user/action cooldown, thread-safe, auto-cleanup).
- [x] Xây dựng `internal/rpg/session` (1 active session/user, TTL, `WithLock` chống double-click, auto-cleanup).
- [x] Tích hợp toàn bộ vào `internal/bot/bot.go` kèm graceful shutdown & unit tests.

**Definition of Done:** `go test ./...` và `go build ./...` xanh 100%, bot khởi động và đóng kết nối DB sạch sẽ.

---

## Giai đoạn 2 — MVP Chơi Được Ngay (Core RPG Loop)
**Mục tiêu:** Người chơi có thể tạo nhân vật, xem hồ sơ, săn quái theo lượt bằng Button, nhận vàng/EXP/đồ và mua vật phẩm.

1. **Domain & Balance (`internal/rpg/model`, `internal/rpg/engine`):**
   - [x] Định nghĩa Class khởi đầu: `Warrior`, `Mage`, `Assassin`, `Archer` (chỉ số gốc + tăng trưởng mỗi cấp).
   - [x] Công thức EXP lên cấp, sát thương vật lý/phép, chí mạng, phòng thủ.
   - [x] Danh mục quái vật theo khu vực/cấp độ và danh mục vật phẩm cơ bản (Bình máu, Bình mana, Vũ khí/Giáp sơ cấp).
2. **Storage Repositories mở rộng:**
   - [x] `inventory_repo.go`: thêm/bớt vật phẩm, trang bị/tháo trang bị, tính tổng chỉ số nhân vật.
3. **Slash Commands & Interactive Flows:**
   - [x] `/start`: Tạo nhân vật (chọn Class bằng Select Menu + đặt tên bằng Modal).
   - [x] `/profile`: Embed hiển thị chỉ số, thanh HP/MP/EXP trực quan, trang bị đang mặc.
   - [x] `/hunt`: Gặp quái ngẫu nhiên, giao diện chiến đấu theo lượt bằng Button (`[⚔️ Đánh]`, `[✨ Kỹ năng]`, `[🧪 Hồi máu]`, `[🏃 Chạy]`).
   - [x] `/inventory`: Xem túi đồ (có phân trang nếu nhiều), dùng vật phẩm / trang bị.
   - [x] `/shop`: Xem cửa hàng, mua vật phẩm bằng vàng.
   - [x] `/daily`: Điểm danh hàng ngày kèm streak thưởng vàng/stamina.

**Definition of Done:** Hoàn thành vòng lặp `/start` → `/hunt` → lên cấp → `/shop` → `/inventory` → `/profile` không lỗi race condition.

---

## Giai đoạn 3 — Chiều Sâu RPG (Progression & Build)
**Mục tiêu:** Tạo động lực cày cuốc dài hạn và đa dạng lối chơi (build).

- **Trang bị & Cường hóa:**
  - [x] Phân bậc độ hiếm: Common → Uncommon → Rare → Epic → Legendary.
  - [x] Dòng chỉ số phụ ngẫu nhiên lưu trong `metadata_json`.
  - [x] Lệnh `/upgrade`: cường hóa trang bị (`+1`, `+2`...) dùng vàng + nguyên liệu, có tỉ lệ thành công/bảo vệ.
- **Kỹ năng & Hiệu ứng trạng thái:**
  - [x] Mỗi Class có 4 kỹ năng mở khóa theo mốc level (tiêu tốn MP / có cooldown lượt).
  - [x] Status effects: Choáng (Stun), Độc (Poison), Thiêu đốt (Burn), Khiên (Shield), Hút máu (Lifesteal).
- **Dungeon / Leo Tháp (`/dungeon`):**
  - [x] Chuỗi nhiều tầng liên tiếp (quái → sự kiện/chọn buff Roguelike → Boss tầng).
  - [x] Rơi nguyên liệu hiếm và trang bị bậc cao.
- **Nhiệm vụ & Năng lượng (`/quest`):**
  - [x] Nhiệm vụ ngày / nhiệm vụ tuần với phần thưởng cố định.
  - [x] Cơ chế hồi phục Stamina theo thời gian.

---

## Giai đoạn 4 — Tương Tác Cộng Đồng (Multiplayer & Social)
**Mục tiêu:** Biến RPG thành hoạt động chung sôi nổi của server Discord.

- [x] **PvP (`/duel @user`):** Thách đấu theo lượt giữa 2 người chơi trong kênh chat (nút Chấp nhận / Từ chối).
- **World Boss:**
  - [x] Boss tự động xuất hiện theo lịch hoặc triệu hồi thủ công (`/boss status|spawn`) trên kênh chỉ định (`RPG_BOSS_CHANNEL_ID`).
  - [x] Cả server bấm nút tham gia góp sát thương, chia thưởng theo tổng damage & last hit.
- **Kinh tế & Xã hội:**
  - [x] `/trade @user`: giao dịch vàng/vật phẩm an toàn có bước xác nhận 2 chiều.
  - [x] `/leaderboard`: bảng xếp hạng theo Level, Lực chiến, Vàng, Tầng Tháp.
  - [x] **Guild / Party (`/guild`):** lập hội, quỹ guild, buff chung và phụ bản tổ đội.

---

## Giai đoạn 4.5 — Hoàn Thiện UX & Vá Lỗ Hổng Gameplay
**Mục tiêu:** Vá các lỗ hổng cân bằng/RAM, bổ sung tiện ích thiết yếu và hợp nhất về `main`.

- [x] Bán đồ (`SellItemTx`) và phân giải trang bị thừa thành `upgrade_stone` / `rare_essence` (`SalvageItemTx`) trong `/inventory`.
- [x] Tạm khóa `/boss spawn` thủ công để chống farm (chờ scheduler tự động).
- [x] Lệnh `/help` tổng hợp hướng dẫn chơi & toàn bộ slash commands.
- [x] Mua nhanh nhiều số lượng (`x1`, `x5`, `x10`) cho vật phẩm stackable tại `/shop`.
- [x] Tùy chọn chọn khu vực săn (`zone`) trong `/hunt`.
- [x] Mở rộng quản trị `/guild`: `kick`, `transfer`, `upgrade` (tiêu quỹ hội đổi EXP).
- [x] Dọn dẹp định kỳ RAM cho `duels`, `trades`, `guildBosses` hết hạn & fix race `trade.MarkDone()`.
- [x] Viết lại `README.md` theo đúng dự án RPG Bot, cập nhật `AGENT.md`/`PROCESS.md` và merge về `main`.

**Definition of Done:** `go test ./...` và `go build ./cmd/bot` xanh 100%, đã merge `main`.

---

## Giai đoạn 5 — Chiều Sâu Endgame & Giữ Chân Người Chơi
**Mục tiêu:** Tạo vòng lặp endgame dài hạn với chế tạo, chuyển chức, chợ bất đồng bộ, thành tựu và pet.

### 5A — Chế tạo, Tái rèn & Chuyển chức
- [x] Schema migration v4: thêm `subclass`, `active_title`, `active_pet_id` vào `players`; tạo bảng `market_listings`, `player_achievements`, `player_pets`.
- [x] `/craft`: Chế tạo trang bị/vật phẩm hiếm (`flame_blade`, `arcane_scepter`, `shadow_cloak`, `dragon_plate`, `phoenix_ring`, `protection_scroll`) từ `rare_essence`, `upgrade_stone`, vàng.
- [x] `/reforge`: Tái rèn (reroll) các dòng chỉ số phụ (`metadata_json.substats`) cho trang bị từ Uncommon trở lên.
- [x] `/advance`: Chuyển chức (Job Advancement) ở **Lv.10+** — 2 nhánh/Class kèm bonus chỉ số và kỹ năng độc quyền:
  - `Warrior` → `Paladin` | `Berserker`
  - `Mage` → `Pyromancer` | `Archmage`
  - `Assassin` → `Shadowblade` | `Venomancer`
  - `Archer` → `Ranger` | `ArcaneArcher`

### 5B — Sàn giao dịch bất đồng bộ (`/market`)
- [x] Treo bán vật phẩm/trang bị khi offline (`list`), duyệt & lọc (`browse`), quản lý đơn (`mine`), mua (`buy`), hủy đơn hoàn đồ (`cancel`).
- [x] Giao dịch atomic chống dupe, giữ nguyên `upgrade_level`, `rarity`, `metadata_json`; **thuế sàn 5%** khi bán thành công để kiểm soát lạm phát vàng.

### 5C — Thành tựu, Danh hiệu & Pet đồng hành
- [x] `/achievement`: Theo dõi mốc (Hunt, Tháp, Duel, Last Hit Boss, Chế tạo, Level, Chuyển chức...), mở khóa nhận thưởng & đeo **Danh hiệu** hiển thị trên `/profile` & `/leaderboard`.
- [x] `/pet`: Sưu tầm, chọn 1 Pet đồng hành (`wolf_pup`, `fire_sprite`, `mini_golem`, `shadow_cat`), tự lên cấp khi thắng trận và cộng chỉ số thụ động vào `EffectiveStats`.

**Definition of Done:** Toàn bộ tính năng Phase 5 có unit/integration test xanh và build thành công.

---

## Giai đoạn 5.5 — Vá Lỗ Hổng Endgame, Hoàn Thiện Market & Merge `main`
**Mục tiêu:** Đóng các lỗ hổng cân bằng còn lại, nâng cấp UX cho `/market` và `/boss`, đồng bộ tài liệu và hợp nhất về `main`.

- [x] **Persistent Cooldown & Chặn farm `/guild raid`:** Tận dụng bảng `player_cooldowns` (`cooldown_repo.go`) áp dụng cooldown 60 phút theo Guild khi triệu hồi Guild Raid mới (không bị reset khi restart bot; raid đang diễn ra vẫn cho thành viên cùng tham gia).
- [x] **Hoàn thiện `/market`:**
  - Tự động quét và hoàn trả vật phẩm cho các đơn treo quá hạn (`ExpireMarketListingsTx` trong cleanup loop và khi duyệt sàn), giữ nguyên `upgrade_level`/`rarity`/`metadata_json` và gộp stack gọn gàng cho vật phẩm xếp chồng.
  - Hỗ trợ nhập `quantity` khi treo bán vật phẩm xếp chồng (`/market list price quantity`).
  - Bổ sung lọc `rarity`, tìm kiếm `search`, sắp xếp `sort` (`newest` / `price_asc` / `price_desc`) và Select Menu **mua nhanh** ngay trên `/market browse`.
- [x] **Sửa UX `/boss status`:** Bỏ gợi ý `/boss spawn` đã khóa, hiển thị đếm ngược tới đợt World Boss tiếp theo theo lịch scheduler.
- [x] Đồng bộ `AGENT.md`, `README.md`, `PLAN.md`, `PROCESS.md`, bổ sung bộ test `rpg_phase55_test.go` và merge `feat/rpg-phase-5` → `main`.

**Definition of Done:** `go test ./...` và `go build ./cmd/bot` xanh 100%, đã merge về `main`.
