 # FLOW.md — Luồng Xử Lý, Kiến Trúc & Chi Tiết Hệ Thống

Tài liệu này mô tả chi tiết **kiến trúc runtime, luồng điều phối tương tác, quy tắc đồng bộ/chống gian lận, giao dịch database (SQLite), công thức tính toán và luồng xử lý từng lệnh** của Discord RPG Bot.

> Nếu bạn muốn xem hướng dẫn chơi cho người dùng cuối, hãy xem **[GUIDE.md](GUIDE.md)**.  
> Tài liệu này đối chiếu trực tiếp từ mã nguồn thực tế trong `cmd/`, `internal/`, `pkg/`.

---

## Mục Lục

1. [Tổng quan kiến trúc & Luồng khởi động / tắt bot](#1-tổng-quan-kiến-trúc--luồng-khởi-động--tắt-bot)
2. [Luồng điều phối tương tác Discord (Routing Pipeline)](#2-luồng-điều-phối-tương-tác-discord-routing-pipeline)
3. [Đồng bộ, Khóa phiên, Cooldown & Chống gian lận](#3-đồng-bộ-khóa-phiên-cooldown--chống-gian-lận)
4. [Lưu trữ SQLite, Migrations & Các Transaction Atomic](#4-lưu-trữ-sqlite-migrations--các-transaction-atomic)
5. [Engine tính toán, Công thức & Thứ tự xử lý lượt](#5-engine-tính-toán-công-thức--thứ-tự-xử-lý-lượt)
6. [Luồng xử lý chi tiết từng chức năng RPG](#6-luồng-xử-lý-chi-tiết-từng-chức-năng-rpg)
   - [6.1. Onboarding & Hồ sơ (`/start`, `/profile`, `/help`, `/daily`)](#61-onboarding--hồ-sơ-start-profile-help-daily)
   - [6.2. Săn quái theo lượt (`/hunt`)](#62-săn-quái-theo-lượt-hunt)
   - [6.3. Tháp Cổ Đại Roguelike (`/dungeon`)](#63-tháp-cổ-đại-roguelike-dungeon)
   - [6.4. Cửa hàng & Túi đồ (`/shop`, `/inventory`)](#64-cửa-hàng--túi-đồ-shop-inventory)
   - [6.5. Cường hóa, Chế tạo & Tái rèn (`/upgrade`, `/craft`, `/reforge`)](#65-cường-hóa-chế-tạo--tái-rèn-upgrade-craft-reforge)
   - [6.6. Chuyển chức nâng cao (`/advance`)](#66-chuyển-chức-nâng-cao-advance)
   - [6.7. Nhiệm vụ, Thành tựu & Pet (`/quest`, `/achievement`, `/pet`)](#67-nhiệm-vụ-thành-tựu--pet-quest-achievement-pet)
   - [6.8. PvP Thách đấu (`/duel`)](#68-pvp-thách-đấu-duel)
   - [6.9. World Boss & Guild Raid (`/boss`, `/guild raid`)](#69-world-boss--guild-raid-boss-guild-raid)
   - [6.10. Giao dịch trực tiếp 2 chiều (`/trade`)](#610-giao-dịch-trực-tiếp-2-chiều-trade)
   - [6.11. Sàn giao dịch bất đồng bộ (`/market`)](#611-sàn-giao-dịch-bất-đồng-bộ-market)
   - [6.12. Bảng xếp hạng & Quản trị Hội (`/leaderboard`, `/guild`)](#612-bảng-xếp-hạng--quản-trị-hội-leaderboard-guild)
7. [Bảng lan truyền sự kiện (Quest / Achievement / Pet / Guild)](#7-bảng-lan-truyền-sự-kiện-quest--achievement--pet--guild)
8. [Tổng hợp Cooldown, TTL, Chi phí & Giới hạn](#8-tổng-hợp-cooldown-ttl-chi-phí--giới-hạn)
9. [Module phụ (Legacy Job Search & `/ping`)](#9-module-phụ-legacy-job-search--ping)

---

## 1. Tổng quan kiến trúc & Luồng khởi động / tắt bot

### 1.1. Sơ đồ kiến trúc tổng thể

```mermaid
flowchart TD
    Main["cmd/bot/main.go"] --> Config["internal/config.Load()"]
    Main --> Logger["pkg/logger.New()"]
    Main --> BotNew["bot.New(cfg, log)"]

    BotNew --> SQLite["storage.NewSQLite(RPG_DB_PATH)"]
    SQLite --> Migrate["store.migrate() (v1 -> v4)"]
    BotNew --> DG["discordgo.New(Bot Token)"]
    BotNew --> Registry["commands.Registry"]
    BotNew --> Router["interactions.Router"]
    BotNew --> Cooldown["cooldown.Manager (RAM)"]
    BotNew --> Session["session.Manager (RAM)"]
    BotNew --> RPG["commands.NewRPGHandler(...)"]

    RPG -->|"Commands() (21 slash cmds)"| Registry
    RPG -->|"RegisterInteractions() (20 prefixes)"| Router
    RPG -->|"SetStackableChecker(model.GetItem)"| SQLite

    DG -->|"OnInteractionCreate"| Dispatch{"i.Type"}
    Dispatch -->|"ApplicationCommand"| Registry
    Dispatch -->|"MessageComponent"| Router
    Dispatch -->|"ModalSubmit"| Router

    RPG --> Engine["internal/rpg/engine"]
    RPG --> Model["internal/rpg/model"]
    RPG --> UI["internal/rpg/ui"]
    RPG --> SQLite
```

### 1.2. Thứ tự khởi động (`main.go` → `bot.New()` → `bot.Start()`)

1. **`config.Load()`** ([config.go](file:///d:/Newfolder/bot/bot-discord/internal/config/config.go)):
   - Đọc `.env` (nếu có) và biến môi trường.
   - Bắt buộc có `DISCORD_TOKEN`.
   - Đọc `DISCORD_GUILD_ID` (đăng ký lệnh theo guild để cập nhật nhanh khi dev, hoặc global nếu để trống), `APP_ENV`, `LOG_LEVEL`, `RPG_DB_PATH` (mặc định `data/rpg.db`), `RPG_BOSS_CHANNEL_ID`, `RPG_BOSS_INTERVAL_MINUTES` (mặc định `180`), cùng cấu hình module job search cũ.
2. **`logger.New()`**: Khởi tạo structured logger (`log/slog`).
3. **`bot.New()`** ([bot.go](file:///d:/Newfolder/bot/bot-discord/internal/bot/bot.go)):
   - Mở SQLite với `storage.NewSQLite(cfg.RPGDBPath, log)` và chạy toàn bộ migration chưa áp dụng.
   - Tạo `discordgo.Session` với intents `IntentsGuilds | IntentsGuildMessages`.
   - Khởi tạo `JobSearchService`, `commands.Registry` (sẵn `/ping`, `/scan`, `/jobs`, `/stats`), `interactions.Router`, `cooldown.Manager`, `session.Manager`.
   - Tạo `commands.NewRPGHandler(store, cooldownMgr, sessionMgr, log)`. Bên trong constructor đăng ký `store.SetStackableChecker(...)` để `market_repo.go` và `social_repo.go` biết vật phẩm nào được phép gộp stack khi hoàn trả/giao dịch.
   - Đăng ký 21 slash commands vào `Registry` và 20 prefix handlers (18 component + 2 modal) vào `Router`.
   - Gắn `handlers.OnReady` và `handlers.OnInteractionCreate`.
4. **`bot.Start()`**:
   - Mở kết nối WebSocket Discord (`b.session.Open()`).
   - Gọi `b.registry.RegisterAll(b.session, b.cfg.GuildID)` đăng ký slash commands lên Discord.
   - Khởi chạy **5 background goroutine** gắn với `b.ctx`:
     1. `b.cooldowns.StartCleanupLoop(b.ctx, 1m)` — xóa cooldown RAM đã hết hạn.
     2. `b.sessions.StartCleanupLoop(b.ctx, 1m)` — xóa session PvE/Dungeon hết TTL.
     3. `b.rpgHandler.StartSocialCleanupLoop(b.ctx, 1m)` — dọn RAM (`duels`, `trades`, `guildBosses`), đồng thời gọi SQLite:
        - `store.ExpireMarketListingsTx(ctx, now)` (hoàn trả đơn `/market` quá 7 ngày).
        - `store.CleanupExpiredCooldowns(ctx, now)` (dọn `player_cooldowns` hết hạn).
     4. `b.rpgHandler.StartWorldBossScheduler(b.ctx, b.session, channelID, intervalMinutes)` — chỉ chạy nếu `RPG_BOSS_CHANNEL_ID` khác rỗng; đặt `nextWorldBossAt = now + interval`, mỗi chu kỳ sẽ tự spawn và gửi thông báo World Boss vào kênh cấu hình.
     5. `b.jobService.StartDailyScheduler(...)` — scheduler của module job search cũ.
5. **Graceful Shutdown (`bot.Close()`)**:
   - Khi nhận `SIGINT`/`SIGTERM`: gọi `b.cancel()` dừng toàn bộ goroutine nền.
   - Nếu `APP_ENV == "development"`, gọi `registry.Cleanup()` để xóa lệnh đã đăng ký.
   - Đóng Discord session và SQLite connection (gom lỗi bằng `errors.Join`).

---

## 2. Luồng điều phối tương tác Discord (Routing Pipeline)

Mọi sự kiện `InteractionCreate` đi qua [interaction.go](file:///d:/Newfolder/bot/bot-discord/internal/handlers/interaction.go):

- **`InteractionApplicationCommand`** → `registry.Dispatch(s, i)` tra map `commands[name]` theo tên slash command.
- **`InteractionMessageComponent`** (Button, StringSelectMenu) → `router.DispatchComponent(s, i)`.
- **`InteractionModalSubmit`** (Form popup) → `router.DispatchModal(s, i)`.

### Quy tắc khớp `custom_id` trong [router.go](file:///d:/Newfolder/bot/bot-discord/internal/interactions/router.go)

- Chuẩn định dạng dùng dấu `:` làm phân cách (`interactions.BuildCustomID` / `ParseCustomID`), tối đa **100 ký tự** (giới hạn Discord).
- Thứ tự ưu tiên:
  1. **Exact match** (`componentExact` / `modalExact`).
  2. **Longest-prefix match** (`componentPrefixes` / `modalPrefixes`): chọn prefix dài nhất mà `strings.HasPrefix(customID, prefix)` trả về `true`.

### Bảng ánh xạ toàn bộ Prefix RPG (`rpg_handler.go`)

| Loại | Prefix đăng ký | Handler | Mẫu `custom_id` thực tế |
|---|---|---|---|
| Component | `rpg:start:class:` | `handleStartClassSelect` | `rpg:start:class:<userID>` |
| Modal | `rpg:start:modal:` | `handleStartModalSubmit` | `rpg:start:modal:<userID>:<classID>` |
| Component | `rpg:battle:` | `handleBattleAction` | `rpg:battle:<attack\|skill\|useskill\|heal\|flee>:<sessionID>` |
| Component | `rpg:inv:` | `handleInventoryInteraction` | `rpg:inv:page:<uid>:<dir>:<page>[:<mode>]` \| `rpg:inv:mode:<uid>:<mode>:<page>` \| `rpg:inv:<use\|sell\|salvage>:<uid>:<page>` |
| Component | `rpg:shop:` | `handleShopInteraction` | `rpg:shop:page:<uid>:<dir>:<page>[:<qty>]` \| `rpg:shop:qty:<uid>:<qty>:<page>` \| `rpg:shop:buy:<uid>:<page>[:<qty>]` |
| Component | `rpg:upgrade:` | `handleUpgradeInteraction` | `rpg:upgrade:select:<uid>` \| `rpg:upgrade:<go\|protect>:<uid>:<invID>` |
| Component | `rpg:dungeon:` | `handleDungeonInteraction` | `rpg:dungeon:<attack\|skill\|useskill\|heal\|flee>:<sessionID>` \| `rpg:dungeon:buff:<sessionID>:<buffID>` |
| Component | `rpg:quest:` | `handleQuestInteraction` | `rpg:quest:claim:<uid>` |
| Component | `rpg:duel:` | `handleDuelInteraction` | `rpg:duel:<accept\|decline\|attack\|skill\|useskill\|forfeit>:<duelID>` |
| Component | `rpg:boss:` | `handleBossInteraction` | `rpg:boss:<attack\|skill>:<bossID>` |
| Component | `rpg:guildboss:` | `handleGuildBossInteraction` | `rpg:guildboss:<attack\|skill>:<bossID>` |
| Component | `rpg:trade:` | `handleTradeInteraction` | `rpg:trade:<gold\|items\|pickitem\|confirm\|cancel>:<tradeID>` |
| Modal | `rpg:trade:goldmodal:` | `handleTradeGoldModal` | `rpg:trade:goldmodal:<tradeID>` |
| Component | `rpg:leaderboard:` | `handleLeaderboardInteraction` | `rpg:leaderboard:...` (lấy tiêu chí từ `data.Values[0]`) |
| Component | `rpg:craft:` | `handleCraftInteraction` | `rpg:craft:make:<uid>` |
| Component | `rpg:reforge:` | `handleReforgeInteraction` | `rpg:reforge:roll:<uid>` |
| Component | `rpg:advance:` | `handleAdvanceInteraction` | `rpg:advance:pick:<uid>:<subclassID>` |
| Component | `rpg:market:` | `handleMarketInteraction` | `rpg:market:listpick:<uid>:<price>[:<qty>]` \| `rpg:market:page:<page>[:<sort>:<rarity>:<search>]` \| `rpg:market:quickbuy:<page>:<sort>:<rarity>:<search>` |
| Component | `rpg:ach:` | `handleAchievementInteraction` | `rpg:ach:title:<uid>` |
| Component | `rpg:pet:` | `handlePetInteraction` | `rpg:pet:<buy\|equip>:<uid>` |

> **Chốt kiểm tra quyền sở hữu (Ownership Check):** Hầu hết UI cá nhân (`/start`, `/inventory`, `/shop`, `/upgrade`, `/quest`, `/craft`, `/reforge`, `/advance`, `/achievement`, `/pet`) đều nhúng `<userID>` vào `custom_id` và từ chối nếu người bấm khác chủ sở hữu. Với `/hunt` và `/dungeon`, kiểm tra `sess.UserID == userID` bên trong `WithLock`. Với `/duel` và `/trade`, kiểm tra người bấm thuộc 2 bên tham gia. Với `/guild raid` (`rpg:guildboss:`), kiểm tra người bấm thuộc đúng `GuildID` sở hữu boss đó.

---

## 3. Đồng bộ, Khóa phiên, Cooldown & Chống gian lận

### 3.1. Quản lý Session (`internal/rpg/session/manager.go`)

- Lưu 2 map trong RAM được bảo vệ bởi `m.mu`: `byID` và `byUserID`.
- **Ràng buộc 1 người chơi = tối đa 1 session hoạt động** (`Create` trả về `ErrUserHasActiveSession` nếu user còn session chưa hết hạn; session cũ đã hết hạn sẽ được dọn tự động ngay khi tạo mới).
- **`WithLock(sessionID, fn)`**:
  1. Tìm session còn hạn qua `Get(sessionID)`.
  2. Khóa mutex riêng của session `s.mu.Lock()`.
  3. **Re-check** sau khi giành khóa (`Get(sessionID)`) để chắc chắn session chưa bị `End` bởi click trước đó.
  4. Thực thi `fn(s)` tuần tự (chống double-click gây chạy 2 lượt song song hoặc nhận thưởng 2 lần).
- **`Touch(sessionID, ttl)`**: gia hạn thời gian sống mỗi khi người chơi thao tác hợp lệ.
- **Khóa chéo giữa combat và túi đồ/lò rèn:** `/inventory` (`use`, `sell`, `salvage`) và `/upgrade` kiểm tra `sessions.GetByUser(userID)` — nếu đang giữa `/hunt` hoặc `/dungeon` thì chặn hoàn toàn để tránh đổi chỉ số/bán đồ đang dùng giữa trận.
- **Deep Copy Snapshot:** Trước khi nhả khóa `WithLock`, `/hunt` gọi `cloneBattleState(battle)` và `/dungeon` gọi `cloneDungeonState(ds)` sao chép toàn bộ slice/map (`Log`, `MonsterEffects`, `PlayerEffects`, `MonsterDrops`, `SkillCooldowns`, `ActiveBuffs`, `BuffChoices`) để UI render bên ngoài khóa hoàn toàn thread-safe.

### 3.2. Hai lớp Cooldown

1. **In-Memory (`cooldown.Manager` — [manager.go](file:///d:/Newfolder/bot/bot-discord/internal/rpg/cooldown/manager.go)):**
   - Khóa theo cặp `(userID, action)`, thread-safe bằng `sync.Mutex`.
   - `TryAcquire(userID, action, duration)` kiểm tra và gán atomically.
   - Dùng cho chống spam ngắn hạn: `hunt`, `dungeon`, `shop_buy`, `daily`, `upgrade`, `craft`, `reforge`, `boss_hit`, `guildboss_hit`.
   - Khi `/hunt` hoặc `/dungeon` lỗi sớm (chưa tạo nhân vật, thiếu stamina, đang có session), handler gọi `cooldowns.Reset(...)` để người chơi không bị phạt cooldown oan.
2. **Persistent SQLite (`player_cooldowns` — [cooldown_repo.go](file:///d:/Newfolder/bot/bot-discord/internal/storage/cooldown_repo.go)):**
   - `TryAcquireCooldown(ctx, key, action, duration, now)` chạy trong transaction SQLite, không bị mất khi restart bot.
   - Dùng cho 2 cơ chế chống farm quan trọng:
     - **Guild Raid:** `key = "guild:<guildID>"`, `action = "guild_raid"`, thời gian **60 phút**.
     - **Thưởng PvP Duel:** `key = "duelpair:<minID>:<maxID>"`, `action = "duel_reward"`, thời gian **10 phút / cặp người chơi**.

### 3.3. Khóa trạng thái Multiplayer (`RPGHandler.socialMu` + mutex từng struct)

- `h.socialMu` (`sync.RWMutex`) chỉ bảo vệ việc tra cứu/thêm/xóa trên các map `duels`, `trades`, `guildBosses` và biến `worldBoss`, `nextWorldBossAt`.
- Mỗi thực thể có `sync.Mutex` riêng:
  - `DuelState.mu`: khóa `Accept`, `Decline`, `ExecuteTurn`, `Snapshot`, `IsExpired`.
  - `WorldBossState.mu`: khóa `Attack`, `TopContributors`, `Snapshot`.
  - `TradeState.mu`: khóa `SetMessage`, `GetMessage`, `SetGold`, `ToggleItem`, `Confirm`, `MarkDone`, `AbortExecution`, `IsExpired`, `Snapshot`.
- Các trạng thái `Duel`, `Trade`, `WorldBoss`, `GuildBoss` lưu **trong RAM** (không persist xuống DB), được dọn mỗi 1 phút bởi `cleanupExpiredSocial`. Kết quả cuối (vàng, đồ, thắng/thua PvP, EXP/quỹ Guild, thành tựu, Pet EXP) đều ghi thẳng xuống SQLite.

---

## 4. Lưu trữ SQLite, Migrations & Các Transaction Atomic

### 4.1. Cấu hình SQLite ([sqlite.go](file:///d:/Newfolder/bot/bot-discord/internal/storage/sqlite.go))

- Driver pure-Go: `modernc.org/sqlite` (không cần CGO).
- `db.SetMaxOpenConns(1)` — đảm bảo single writer connection ổn định trong process bot và giữ sống `:memory:` khi chạy unit test.
- PRAGMAs khi mở DB:
  - `PRAGMA foreign_keys = ON;`
  - `PRAGMA busy_timeout = 5000;`
  - `PRAGMA journal_mode = WAL;` (chỉ bật khi không phải `:memory:`).

### 4.2. Sơ đồ quan hệ dữ liệu (Migrations v1 → v4)

```mermaid
erDiagram
    players ||--o{ inventory_items : "owns"
    players ||--o{ player_quests : "tracks"
    players ||--o{ guild_members : "joins"
    players ||--o{ market_listings : "sells"
    players ||--o{ player_achievements : "unlocks"
    players ||--o{ player_pets : "collects"
    guilds ||--o{ guild_members : "has"

    players {
        TEXT user_id PK
        TEXT name
        TEXT class
        INTEGER level
        INTEGER exp
        INTEGER gold
        INTEGER hp
        INTEGER max_hp
        INTEGER mp
        INTEGER max_mp
        INTEGER atk
        INTEGER def
        REAL crit_rate
        INTEGER stamina
        INTEGER max_stamina
        DATETIME stamina_updated_at
        INTEGER daily_streak
        DATETIME last_daily_at
        INTEGER tower_floor
        INTEGER duel_wins
        INTEGER duel_losses
        TEXT subclass
        TEXT active_title
        TEXT active_pet_id
    }

    inventory_items {
        INTEGER id PK
        TEXT user_id FK
        TEXT item_id
        INTEGER quantity
        INTEGER equipped
        INTEGER upgrade_level
        TEXT rarity
        TEXT metadata_json
    }

    player_cooldowns {
        TEXT user_id PK
        TEXT action PK
        DATETIME expires_at
    }

    player_quests {
        TEXT user_id PK
        TEXT quest_id PK
        TEXT period_key PK
        TEXT period
        INTEGER progress
        INTEGER target
        INTEGER claimed
    }

    guilds {
        INTEGER id PK
        TEXT name UK
        TEXT leader_id FK
        TEXT description
        INTEGER level
        INTEGER exp
        INTEGER fund
    }

    guild_members {
        INTEGER guild_id PK
        TEXT user_id UK
        TEXT role
        INTEGER contributed
    }

    market_listings {
        INTEGER id PK
        TEXT seller_id FK
        TEXT item_id
        INTEGER quantity
        INTEGER upgrade_level
        TEXT rarity
        TEXT metadata_json
        INTEGER price
        TEXT status
        TEXT buyer_id
        DATETIME expires_at
    }

    player_achievements {
        TEXT user_id PK
        TEXT achievement_id PK
        INTEGER progress
        INTEGER unlocked
        DATETIME unlocked_at
    }

    player_pets {
        INTEGER id PK
        TEXT user_id FK
        TEXT pet_id
        TEXT name
        INTEGER level
        INTEGER exp
        INTEGER active
    }
```

Lịch sử version migration ([migrations.go](file:///d:/Newfolder/bot/bot-discord/internal/storage/migrations.go)):
- **v1 (`initial_rpg_schema`)**: `players`, `inventory_items`, `player_cooldowns` (+ index `idx_inventory_user_id`, `idx_inventory_user_item`).
- **v2 (`rpg_phase3_progression`)**: thêm `tower_floor`, `stamina_updated_at` vào `players`; tạo `player_quests`.
- **v3 (`rpg_phase4_social`)**: thêm `duel_wins`, `duel_losses` vào `players`; tạo `guilds`, `guild_members`.
- **v4 (`rpg_phase5_endgame`)**: thêm `subclass`, `active_title`, `active_pet_id` vào `players`; tạo `market_listings`, `player_achievements`, `player_pets`.

### 4.3. Chi tiết các helper & transaction atomic quan trọng

| Repository | Hàm | Cơ chế xử lý & Ràng buộc an toàn |
|---|---|---|
| `inventory_repo.go` | `addItemTx` | Nếu `stackable = true`: cộng dồn vào row đầu tiên có `equipped = 0` (`ORDER BY id ASC`). Nếu `stackable = false`: chèn `qty` dòng riêng biệt (`quantity = 1`). |
| `inventory_repo.go` | `consumeItemTx` | Tính tổng `SUM(quantity)` của mọi stack chưa mặc (`equipped = 0`). Nếu đủ, quét lần lượt từng stack (`ORDER BY id ASC`), xóa row hết hoặc trừ phần dư — hỗ trợ trừ nguyên liệu nằm rải ở nhiều stack. |
| `inventory_repo.go` | `SetItemEquipped` | Khi mặc đồ, tự động gỡ toàn bộ đồ đang mặc cùng slot (`item_id IN conflictItemIDs`) trước khi bật `equipped = 1`. |
| `inventory_repo.go` | `BuyItem` | Kiểm tra vàng, trừ vàng, thêm đồ trong 1 transaction. |
| `inventory_repo.go` | `SellItemTx` | Chặn nếu `equipped != 0` (`ErrItemEquipped`) hoặc thiếu số lượng. Trừ/xóa row rồi cộng `unitPrice * qty` vàng. |
| `inventory_repo.go` | `SalvageItemTx` | Chặn nếu `equipped != 0`. Xóa row trang bị và cộng các nguyên liệu phần thưởng (`upgrade_stone`, `rare_essence`) dưới dạng stackable. |
| `inventory_repo.go` | `UpgradeItemTx` | Trừ vàng + `upgrade_stone` + (tùy chọn) 1 `protection_scroll` + cập nhật `upgrade_level` cùng lúc. |
| `inventory_repo.go` | `CraftItemTx` | Kiểm tra vàng, trừ toàn bộ nguyên liệu bằng `consumeItemTx`, trừ vàng, chèn vật phẩm đích kèm `metadata_json` substats. |
| `inventory_repo.go` | `ReforgeItemTx` | Kiểm tra vàng, tồn tại item, trừ `upgrade_stone`, trừ vàng, ghi đè `metadata_json` mới (giữ nguyên `rarity`, `upgrade_level`). |
| `quest_repo.go` | `IncrementQuestProgress` | `INSERT ... ON CONFLICT DO UPDATE` với `MIN(target, progress + delta)` tránh vượt mốc target. |
| `quest_repo.go` | `ClaimQuestReward` | Xác nhận `progress >= target && claimed == 0`, đánh dấu `claimed = 1`, cộng vàng & item thưởng trong 1 tx (chống nhận trùng). |
| `social_repo.go` | `ExecuteTradeTx` | Chặn tự trade chính mình, kiểm tra số dư vàng 2 bên, xác thực từng `invID` (đúng chủ, chưa mặc, chống trùng ID trong mảng via `seen`), chuyển item qua `transferTradeItemsTx` (tự gộp stack nếu stackable & nguyên bản `upgrade_level = 0 && metadata_json = '{}'`), cuối cùng cộng/trừ chênh lệch vàng ròng `goldB - goldA`. |
| `social_repo.go` | `RecordDuelResult` | `duel_wins + 1`, cộng `goldReward` cho người thắng và `duel_losses + 1` cho người thua. |
| `social_repo.go` | `DonateGuildFund` / `SpendGuildFund` / `AddGuildExp` | Kiểm tra quyền/quỹ, tăng/giảm quỹ và lặp level-up đến tối đa **Lv.10** (mỗi cấp cần `level * 200` EXP Guild). `Donate`: `exp += amount / 5`. `Spend`: `exp += amount / 2` (tối thiểu 10 vàng quỹ). |
| `market_repo.go` | `ListMarketItemQtyTx` | Chặn `equipped != 0`, kiểm tra đủ `qty`, xóa hoặc giảm stack trong `inventory_items`, chèn row `market_listings` (`status = 'active'`, `expires_at = now + 7d`). |
| `market_repo.go` | `BuyMarketListingTx` | Chặn tự mua đơn của mình, kiểm tra `status == 'active'` & chưa quá hạn, đủ vàng. Đánh dấu `status = 'sold'` **có điều kiện** `WHERE id = ? AND status = 'active'` (check `RowsAffected == 1`) trước khi chuyển tiền (`sellerProceeds = price - floor(price * 0.05)`) và giao đồ qua `deliverMarketItemTx`. |
| `market_repo.go` | `CancelMarketListingTx` | Kiểm tra chủ đơn và `status = 'active'`, đổi `cancelled` có điều kiện rồi hoàn đồ qua `deliverMarketItemTx`. |
| `market_repo.go` | `ExpireMarketListingsTx` | Quét toàn bộ đơn `status = 'active' AND expires_at <= now`, từng đơn đổi `expired` có điều kiện và hoàn trả về túi người bán qua `deliverMarketItemTx`. |
| `market_repo.go` | `deliverMarketItemTx` | Nếu vật phẩm stackable **và** nguyên bản (`upgrade_level == 0 && metadata_json == '{}'`), tự cộng gộp vào stack chưa mặc đang có; ngược lại tạo row mới giữ nguyên mọi thuộc tính. |
| `endgame_repo.go` | `UpdateAchievementProgress` | Hỗ trợ 2 chế độ: `isHighWater = true` (lấy `max(old, value)`) hoặc cộng dồn (`old + value`). Tự mở khóa đúng 1 lần (`newlyUnlocked = true`) khi đạt `target`. |
| `endgame_repo.go` | `BuyPetTx` / `EquipPet` / `AddActivePetExp` | Chặn mua trùng Pet. Tự trang bị nếu chưa có Pet nào active. `EquipPet` đồng bộ cả bảng `player_pets.active` lẫn `players.active_pet_id`. |

---

## 5. Engine tính toán, Công thức & Thứ tự xử lý lượt

### 5.1. Pipeline tính chỉ số thực tế (`computeFullEffectiveStats`)

Mỗi lần `/profile`, `/hunt`, `/dungeon`, `/duel`, `/boss`, `/guild raid`, `/leaderboard` cần chỉ số chiến đấu, bot gọi `computeFullEffectiveStats(ctx, player)`:

```text
Base Stats (players table: max_hp, max_mp, atk, def, crit_rate)
  │
  ├─► + Trang bị đang mặc (equipped = 1)
  │      • Base item stat × RarityMultiplier × (1 + upgrade_level × 0.12)
  │      • Crit item base × RarityMultiplier (không nhân theo cấp cường hóa)
  │      • + Substats ngẫu nhiên từ metadata_json
  │
  ├─► + Bonus Subclass (nếu đã /advance ở Lv.10+)
  │      • Clamp CritRate vào [0, 0.85]
  │
  ├─► + Buff Pet đồng hành (ApplyPetBuff — nhân theo cấp Pet 1..10)
  │      • Clamp CritRate <= 0.85
  │
  └─► + Buff Guild (ApplyGuildBuff — +2% ATK & +2% DEF mỗi cấp Guild, tối đa Lv.10 = +20%)
```

- **Trần CRIT:** CRIT gốc tối đa (`MaxBaseCritRate`) là **`75%`**; tổng CRIT sau mọi buff (`MaxTotalCritRate`) là **`85%`**.
- **Hệ số độ hiếm:**

| Độ hiếm | `StatMultiplier` | Số dòng Substat | Phần thưởng phân giải (`ComputeSalvageRewards`) |
|---|---|---|---|
| `common` | `1.00x` | 0 | 1 `upgrade_stone` |
| `uncommon` | `1.15x` | 1 | 2 `upgrade_stone` |
| `rare` | `1.35x` | 2 | 3 `upgrade_stone` + 35% cơ hội 1 `rare_essence` |
| `epic` | `1.60x` | 3 | 5 `upgrade_stone` + 1 `rare_essence` |
| `legendary` | `2.00x` | 4 | 8 `upgrade_stone` + 2 `rare_essence` |

*(Cộng thêm `upgradeLevel / 2` viên `upgrade_stone` nếu đồ đã cường hóa từ `+2` trở lên.)*

### 5.2. Công thức tiến trình & tài nguyên

- **EXP lên cấp (`ExpToNextLevel(level)`):**
  $$\text{EXP}_{\text{next}}(\text{lv}) = 100 + 75(\text{lv} - 1) + 25(\text{lv} - 1)^2$$
  Khi lên cấp (`ApplyExp`): cộng tăng trưởng HP/MP/ATK/DEF/CRIT theo Class và hồi đầy HP/MP. Ở `grantBattleVictoryRewards`, sau khi `ApplyExp` xong bot tính lại `computeFullEffectiveStats` rồi gán `HP = newStats.MaxHP`, `MP = newStats.MaxMP` để không bị thiếu phần HP/MP cộng từ đồ/Pet/Guild.
- **Hồi Stamina thụ động (`RegenerateStamina`):** +1 Stamina mỗi **5 phút** (`StaminaRegenInterval`). Khi chưa đầy `MaxStamina`, mốc `StaminaUpdatedAt` chỉ tiến lên đúng bội số của 5 phút đã tiêu thụ (`+ regen * 5m`) để **không bị mất phần thời gian lẻ đang tích lũy**.
- **Điểm danh `/daily` (`DailyReward(streak)`):** Tính theo **ngày lịch UTC (00:00)**.
  - Nếu `lastDate == yesterday` → `streak + 1`, ngược lại → reset `streak = 1`.
  - `tier = min(streak - 1, 6)` (tối đa ở ngày thứ 7).
  - $\text{Gold} = 100 + 30 \times \text{tier}$ (`100` → `280`), $\text{Stamina} = 30 + 5 \times \text{tier}$ (`30` → `60`).
- **Lực chiến (`CombatPower`):**
  $$\text{Power} = \left\lfloor\frac{\text{MaxHP}}{4}\right\rfloor + \left\lfloor\frac{\text{MaxMP}}{6}\right\rfloor + 4\cdot\text{ATK} + 3\cdot\text{DEF} + \text{round}(120\cdot\text{CritRate}) + 10\cdot\text{Level}$$
- **Buff Guild (`GuildBuffForLevel(level)`):** cấp `1..10`: `ATKPct = 2% * lv`, `DEFPct = 2% * lv`, `EXPPct = 3% * lv` (làm tròn tối thiểu `+1 EXP` khi có thưởng EXP dương).
- **Cường hóa (`ComputeUpgradeSpec(lv)`):**
  - `GoldCost = 80 + 60·lv + 20·lv²`
  - `StoneCost = 1 + floor(lv / 2)`
  - `SuccessRate = max(0.25, 0.90 - 0.075·lv)`
  - `DropOnFail = (lv >= 3)` (từ `+3` trở lên rớt 1 cấp nếu thua mà không dùng `protection_scroll`).
- **Scale quái theo cấp (`scaleMonster`):** Nếu `playerLevel > monster.BaseLevel`, gọi `delta = playerLevel - BaseLevel`: HP/ATK/DEF `× (1 + 0.12·delta)`, EXP `× (1 + 0.10·delta)`, Gold `× (1 + 0.08·delta)`.

### 5.3. Công thức sát thương (`CalculateDamage`)

1. `effDef = def * (1 - ignoreDefRatio)`.
2. Nếu sát thương phép (`DamageMagical`): `effDef *= 0.65` (xuyên 35% DEF).
3. `mitigation = 100 / (100 + effDef * 2.5)`.
4. `variance` ngẫu nhiên trong `[0.90, 1.10]`.
5. `raw = atk * multiplier * mitigation * variance`.
6. Nếu roll `< critRate`: `raw *= 1.50` (`isCrit = true`).
7. Kết quả tối thiểu là **1 sát thương**.

### 5.4. Thứ tự xử lý 1 lượt PvE (`BattleState.endPlayerTurn`)

```mermaid
flowchart TD
    Action["Hành động người chơi:<br/>attack / skill / useskill / heal / flee(thất bại)"] --> CheckM1{"MonsterHP == 0?"}
    CheckM1 -->|"Có"| Win["Status = BattleWon"]
    CheckM1 -->|"Không"| DoT["tickMonsterEffects():<br/>Trừ HP do Poison / Burn & giảm lượt hiệu ứng"]
    DoT --> CheckM2{"MonsterHP == 0?"}
    CheckM2 -->|"Có"| Win
    CheckM2 -->|"Không"| Stun{"Quái đang bị Stun?"}
    Stun -->|"Có"| LogStun["Ghi log mất lượt"]
    Stun -->|"Không"| Counter["monsterCounterAttack():<br/>Trừ vào PlayerShield trước, phần dư trừ PlayerHP"]
    Counter --> CheckP{"PlayerHP == 0?"}
    CheckP -->|"Có"| Lose["Status = BattleLost"]
    CheckP -->|"Không"| CD["Giảm SkillCooldowns (-1) & Turn++"]
    LogStun --> CD
```

- **Quyền sử dụng kỹ năng (`model.GetSkillForBuild`):** Chỉ chấp nhận kỹ năng thuộc bộ 4 skill gốc của `Class` **hoặc** kỹ năng độc quyền của đúng nhánh `Subclass` mà người chơi đã chọn (chặn việc cast kỹ năng của nhánh đối lập).
- **Lifesteal:** Tính trên sát thương gây ra (`max(1, round(dmg * ratio))`), cộng hồi thẳng vào `PlayerHP` tối đa bằng `PlayerMaxHP`. Riêng trong `BattleState`, nếu người chơi có buff Roguelike `LifestealBonus` ở `/dungeon`, nó áp dụng cả cho đòn đánh thường và cộng dồn với skill hút máu.
- **Lưu ý đặc biệt của `shield_bash`:** vừa tạo Khiên `20% MaxHP` vừa roll `45%` Choáng 1 lượt.
- **Cooldown skill:** Khi tung skill có `Cooldown = c > 0`, gán `SkillCooldowns[id] = c + 1` vì cuối chính lượt đó vòng giảm cooldown sẽ trừ đi `1`.

---

## 6. Luồng xử lý chi tiết từng chức năng RPG

### 6.1. Onboarding & Hồ sơ (`/start`, `/profile`, `/help`, `/daily`)

- **`/start`** ([rpg_start.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_start.go)):
  1. Kiểm tra `store.GetPlayer(userID)` — nếu đã tồn tại thì trả ephemeral nhắc dùng `/profile`.
  2. Gửi `StartClassSelectView(userID)` với Select Menu chọn 4 Class (`Warrior`, `Mage`, `Assassin`, `Archer`).
  3. User chọn Class → `handleStartClassSelect` xác thực `parts[3] == user.ID` rồi mở **Modal** (`StartNameModal`) yêu cầu nhập tên `character_name`.
  4. User submit → `handleStartModalSubmit` → `createCharacter`: validate độ dài tên (2–24 rune), gọi `engine.NewPlayer` (Lv.1, `50 Vàng`, `100/100 Stamina`), lưu DB, tặng **2x `hp_potion_small` + 1x `mp_potion_small`**, gửi `WelcomeEmbed`.
- **`/profile [@user]`** ([rpg_profile.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_profile.go)):
  - Gọi `loadProfile`: đọc `players` → chạy `RegenerateStamina` (nếu có hồi thì ghi ngược lại DB) → gọi `computeFullEffectiveStats` (cộng trang bị + Subclass + Pet + Guild) → render `ProfileEmbed`.
- **`/daily`** ([rpg_daily.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_daily.go)):
  1. Cooldown `3s`.
  2. Gọi `engine.EvaluateDaily(player, nowUTC)`. Nếu chưa đủ ngày mới (trước 00:00 UTC) → báo thời gian chờ còn lại.
  3. Gọi **`engine.RegenerateStamina(player, now)` trước** khi cộng stamina thưởng (đảm bảo không mất tiến độ hồi stamina đang chạy).
  4. Cập nhật `DailyStreak`, `LastDailyAt`, `Gold`, `Stamina = min(MaxStamina, Stamina + eval.Stamina)` → `UpdatePlayer` → kích hoạt `AchEventGold`.
- **`/help`** ([rpg_help.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_help.go)): Trả embed tĩnh tổng hợp toàn bộ lệnh cơ bản, tiến trình/endgame và cộng đồng.

### 6.2. Săn quái theo lượt (`/hunt`)

File: [rpg_hunt.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_hunt.go)

1. Khởi tạo `/hunt [zone]`:
   - `cooldowns.TryAcquire(userID, "hunt", 5s)`.
   - `startHuntInZone`: gọi `loadProfile` (có hồi Stamina) → kiểm tra `Stamina >= 10` → tạo `BattleState` (tự chọn quái theo cấp nếu `zone` rỗng, hoặc theo khu vực chọn) → `sessions.Create(userID, "battle", 5m, battle)` → trừ `10 Stamina`, đồng bộ `HP/MP` và lưu DB (nếu `UpdatePlayer` lỗi thì gọi `sessions.End` để rollback session).
2. Mỗi lượt bấm nút / chọn skill (`handleBattleAction`):
   - `sessions.WithLock(sessionID, ...)`: kiểm tra `sess.UserID == userID`, gia hạn TTL `5m`.
   - Với `heal`: `consumeBestHPPotion` tự chọn `hp_potion_medium` nếu thiếu `>= 80 HP`, ngược lại ưu tiên `hp_potion_small` (fallback sang loại còn lại nếu hết), trừ 1 bình trong DB trước khi gọi `battle.PlayerHeal`.
   - Với `flee`: tỉ lệ chạy thành công **70%**; nếu thất bại quái phản công ngay.
   - Khi `battle.Status != BattleOngoing`: chạy `finalizeBattle` rồi `sessions.End(sessionID)`.
   - Luôn trả bản sao sâu `cloneBattleState(battle)` để cập nhật message an toàn.
3. Kết thúc trận (`finalizeBattle`):
   - **Thắng (`BattleWon`):** `grantBattleVictoryRewards(ctx, battle, 0)` (cộng Guild EXP buff, `ApplyExp`, tính lại max HP/MP khi lên cấp, roll loot kèm rarity & substats), cập nhật `QuestEventHuntWin (+1)`, `AchEventHuntWin (+1)`, `AchEventLevel`, `AchEventGold`, cộng Pet EXP `max(15, MonsterExpReward / 3)`.
   - **Thua (`BattleLost`):** mất `min(50, Gold / 10)` vàng, hồi sinh về `30% MaxHP` và `max(PlayerMP, 30% MaxMP)`.
   - **Chạy (`BattleFled`):** lưu đúng `battle.PlayerHP` và `battle.PlayerMP`.

### 6.3. Tháp Cổ Đại Roguelike (`/dungeon`)

File: [rpg_dungeon.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_dungeon.go)

```mermaid
stateDiagram-v2
    [*] --> DungeonCombat : /dungeon (tốn 15 Stamina, Floor = TowerFloor + 1)
    DungeonCombat --> DungeonBuffEvent : Thắng quái gác cửa (thưởng + Roll 3 Buff)
    DungeonCombat --> DungeonFailed : Thua (hồi 30% HP/MP) / Rút lui (lưu HP/MP thực)
    DungeonBuffEvent --> DungeonBoss : Chọn 1/3 Buff Roguelike (ApplyBuff)
    DungeonBoss --> DungeonCleared : Thắng Boss tầng (lưu kỷ lục TowerFloor)
    DungeonBoss --> DungeonFailed : Thua / Rút lui
    DungeonCleared --> [*]
    DungeonFailed --> [*]
```

- **Chi phí & Session:** Cooldown `8s`, tốn `15 Stamina`, TTL `10m`.
- **Scaling tầng:**
  - Quái thường tầng `F`: lấy quái theo `max(playerLevel, F+1)`, scale `× (1 + 0.12*(F-1))`.
  - Boss tầng `F`: luân phiên `model.TowerBosses[(F-1) % len]`, scale HP/ATK/DEF `× (1 + 0.18*(F-1))`, EXP/Gold `× (1 + 0.15*(F-1))`.
- **Buff Roguelike:** Chọn 1 trong 3 buff ngẫu nhiên (không trùng) cộng `ATKRatioBonus`, `DEFRatioBonus`, `CritBonus`, `LifestealBonus`, hoặc hồi `50% HP / 60% MP` ngay trước khi gặp Boss.
- **Phần thưởng khi thắng Boss (`DungeonCleared`):** `grantBattleVictoryRewards` với `floorBonus = ds.Floor` (tăng tỉ lệ rơi đồ hiếm), cập nhật `player.TowerFloor = ds.Floor` nếu phá kỷ lục, ghi `QuestEventDungeonWin (+1)`, `AchEventTowerFloor` (high-water), cộng **+40 Pet EXP**.
- **Rút lui (`flee`):** Luôn thành công (không bị quái đánh bồi), lấy trực tiếp player bằng `store.GetPlayer` (không gọi `loadProfile` để khỏi phát sinh thao tác phụ không cần thiết) và lưu `HP = max(1, b.PlayerHP)`, `MP = max(0, b.PlayerMP)`.

### 6.4. Cửa hàng & Túi đồ (`/shop`, `/inventory`)

- **`/shop`** ([rpg_shop.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_shop.go)):
  - Phân trang 5 mục/trang, chọn số lượng mua `x1 / x5 / x10` (nếu vật phẩm không `Stackable`, tự ép về `qty = 1`).
  - Cooldown mua `1s`. Gọi atomic `store.BuyItem`, ghi nhận `QuestEventShopBuy (+1)`.
- **`/inventory`** ([rpg_inventory.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_inventory.go)):
  - Phân trang 5 mục/trang với 3 chế độ chuyển đổi trực tiếp trên Embed:
    1. **`use`:** Dùng vật phẩm tiêu hao (hồi HP/MP/Stamina ngay ngoài trận) hoặc mặc/tháo trang bị (tự gỡ đồ cùng slot, kiểm tra `MinLevel`, sau khi tháo tự clamp lại `player.HP`/`MP` theo `computeFullEffectiveStats`).
    2. **`sell`:** Bán đồ chưa mặc theo `SellPrice` qua `SellItemTx` (hỗ trợ chọn số lượng **`x1` / `x5` / `Bán hết stack`**), ghi `AchEventGold` (high-water).
    3. **`salvage`:** Phân giải trang bị chưa mặc qua `SalvageItemTx` nhận `upgrade_stone` và `rare_essence`.

### 6.5. Cường hóa, Chế tạo & Tái rèn (`/upgrade`, `/craft`, `/reforge`)

- **`/upgrade`** ([rpg_upgrade.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_upgrade.go)):
  - Chặn nếu đang trong session chiến đấu. Cooldown `1s`.
  - Hỗ trợ 2 nút: **Cường hóa** (`go`) và **Cường hóa + Bảo Vệ** (`protect`, tốn thêm 1 `protection_scroll`).
  - Thực thi `UpgradeItemTx` atomic, ghi `QuestEventUpgrade (+1)` dù thành công hay thất bại.
- **`/craft`** ([rpg_craft.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_craft.go)):
  - Cooldown `1s`. Nếu vật phẩm đích là trang bị, tự gọi `engine.RollSubstats(recipe.Rarity, rng)`.
  - Thực thi `CraftItemTx` atomic (trừ đủ nguyên liệu xuyên nhiều stack), ghi `AchEventCraft (+1)`.
- **`/reforge`** ([rpg_reforge.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_reforge.go)):
  - Cooldown `1s`. Chỉ nhận trang bị có `SubstatCount > 0` (`Uncommon+`).
  - Chi phí cố định: **`100 Vàng + 2 Đá Cường Hóa`**. Roll lại toàn bộ `metadata_json.substats`, giữ nguyên `rarity` & `upgrade_level`.
  - **Giới hạn an toàn Discord UI:** hiển thị tóm tắt tối đa 20 dòng trong Embed, tối đa 25 mục trong Select Menu, và cắt mô tả ở `3900` rune tránh lỗi 4096 ký tự của Discord.

### 6.6. Chuyển chức nâng cao (`/advance`)

File: [rpg_advance.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_advance.go)

- Yêu cầu `player.Subclass == ""` và `player.Level >= 10`.
- Hiển thị đúng 2 nhánh Subclass của `Class` gốc (8 nhánh tổng cộng).
- Khi bấm `Chọn <Subclass>`: xác thực nhánh thuộc `BaseClass`, lưu `players.subclass` (**vĩnh viễn**), ghi nhận `AchEventAdvance` (high-water). Từ lúc này `ComputeEffectiveStats` cộng chỉ số thưởng và `UnlockedSkillsWithSubclass` mở thêm kỹ năng độc quyền dùng được trong `/hunt`, `/dungeon` và `/duel`.

### 6.7. Nhiệm vụ, Thành tựu & Pet (`/quest`, `/achievement`, `/pet`)

- **`/quest`** ([rpg_quest.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_quest.go)):
  - Key chu kỳ: ngày = `YYYY-MM-DD` (UTC), tuần = `YYYY-Www` (ISO week UTC).
  - Bảng tiến độ tự động cộng qua `recordQuestEvent`. Khi chọn nhận thưởng trên Select Menu → `ClaimQuestReward` atomic → cập nhật `AchEventGold`.
- **`/achievement`** ([rpg_achievement.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_achievement.go)):
  - Mở khóa và **tự động phát thưởng** (vàng + vật phẩm) ngay trong `recordAchievementEvent` khi sự kiện kích hoạt chạm mốc.
  - Menu trong `/achievement` cho phép đeo 1 danh hiệu đã mở khóa (hoặc `"none"` để gỡ) — hiển thị trên `/profile` và `/leaderboard`.
- **`/pet`** ([rpg_pet.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_pet.go)):
  - Mua 1 lần bằng vàng (`BuyPetTx`, tự kích hoạt nếu là Pet đầu tiên), đổi Pet dẫn theo (`EquipPet`).
  - Pet active tự nhận EXP từ `/hunt`, `/dungeon`, World Boss và Guild Raid (tối đa **Lv.10**, EXP cần = `80 + (lv - 1) * 60`).

### 6.8. PvP Thách đấu (`/duel`)

File: [rpg_duel.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_duel.go)

- **Khởi tạo:** `/duel @opponent` (chặn tự đấu hoặc đấu với bot). Tải đầy đủ chỉ số `loadProfile` của 2 bên (gồm trang bị, Subclass, Pet, Guild) và tạo `DuelState` ở trạng thái `DuelPending` lưu vào `h.duels`.
- **Chấp nhận / Từ chối:** Chỉ `Opponent` được bấm `accept`; cả 2 bên đều có thể bấm `decline`.
- **Trong trận (`DuelActive`):**
  - Thực thi dưới `DuelState.mu`.
  - Hỗ trợ `attack`, `skill` (starter skill), `useskill` (Select Menu chứa **đầy đủ 4 skill Class + skill Subclass**), và `forfeit`.
  - Kiểm tra đúng lượt `d.TurnUserID == actorID` (trừ `forfeit` được phép bất cứ lúc nào).
  - Sau mỗi đòn: trừ khiên (`absorbDuelShield`), áp dụng DoT/lifesteal/shield, kiểm tra HP=0, giảm cooldown của người đánh, tick hiệu ứng trên đối thủ; nếu đối thủ bị `Stun` thì người đánh được đi tiếp thêm lượt.
- **Chống farm phần thưởng (`finalizeDuelOutcome`):**
  1. Nếu `snap.Forfeited && snap.Turn < 3` (đầu hàng sớm trước lượt 3): **không** cộng vàng, không ghi `duel_wins`/`losses`, không tính Quest hay Thành tựu. (KO hợp lệ trong 1–2 lượt vẫn được thưởng.)
  2. Kiểm tra cooldown bền vững `duelpair:<minID>:<maxID>` (`10 phút`). Nếu còn cooldown thì vẫn hiển thị thắng nhưng đánh dấu **trận giao hữu** (không phát thưởng).
  3. Nếu hợp lệ: ghi `RecordDuelResult` (**+40 Vàng**), cập nhật `QuestEventDuelPlay` cho **cả hai bên**, `AchEventDuelWin` và `AchEventGold` cho người thắng.

### 6.9. World Boss & Guild Raid (`/boss`, `/guild raid`)

Files: [rpg_boss.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_boss.go), [rpg_guild.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_guild.go)

- **`/boss spawn`** đã được gỡ khỏi autocomplete slash command để cân bằng sự kiện.
- **World Boss tự động:**
  - `StartWorldBossScheduler` spawn boss mới mỗi `RPG_BOSS_INTERVAL_MINUTES` (mặc định 180 phút, TTL boss `45 phút`) nếu không có boss đang sống, và gửi Embed trực tiếp vào `RPG_BOSS_CHANNEL_ID`.
  - `/boss status`: nếu chưa có boss sẽ hiển thị đếm ngược tới `nextWorldBossAt`.
- **Guild Raid (`/guild raid`):**
  - `startOrGetGuildRaid`: nếu Guild đang có boss còn sống & chưa hết hạn (`TTL = 20 phút`) thì trả lại chính boss đó để nhiều thành viên cùng vào đánh.
  - Nếu chưa có boss: gọi `store.TryAcquireCooldown("guild:<id>", "guild_raid", 60m)`. Nếu bị race đồng thời với thành viên khác vừa spawn xong, bot kiểm tra lại RAM lần 2 để cho họ vào chung trận thay vì báo lỗi.
- **Cơ chế đánh & Chia thưởng (`WorldBossState.Attack` + `distributeBossRewards`):**
  - Kiểm tra boss còn sống & tải nhân vật trước khi trừ cooldown đánh `6s`/người (`boss_hit` / `guildboss_hit`).
  - Nút `[Kỹ năng]` trên Boss ưu tiên kỹ năng độc quyền **Subclass** (nếu đã chuyển chức), ngược lại dùng `StarterSkill`, có cooldown riêng **`18 giây`/người** (`BossSkillCooldown`) để giữ vai trò cho nút `[Tấn công]`.
  - Khi `HP == 0` (`res.Defeated == true`), handler gọi `InteractionResponseDeferredMessageUpdate` trước khi chạy `distributeBossRewards` và chỉnh sửa message qua webhook để không bị timeout 3s của Discord. Chia thưởng cho mọi người đóng góp:
    - `gold = max(25, RewardGold * damage / totalDamage)`
    - `exp = max(20, RewardExp * damage / totalDamage)` (được cộng thêm **Guild EXP Buff**)
    - Người **Last Hit**: **+200 Vàng** + `AchEventBossLastHit (+1)`.
    - **Top 1 Damage** hoặc **Last Hit**: **+1 ✨ `rare_essence`**.
    - **Pet EXP:** World Boss **+60 EXP**, Guild Raid **+40 EXP**.
    - Nếu là **Guild Raid**: cộng thẳng cho Guild **`+150 EXP`** và **`+200 Quỹ`**.

### 6.10. Giao dịch trực tiếp 2 chiều (`/trade`)

File: [rpg_trade.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_trade.go)

```mermaid
sequenceDiagram
    actor A as Người chơi A
    actor B as Người chơi B
    participant H as RPGHandler
    participant T as TradeState (RAM + Mutex)
    participant DB as SQLite

    A->>H: /trade @B
    H->>T: NewTradeState(A, B)
    H-->>A: Render Embed chính (lưu ChannelID + MessageID)

    A->>H: Đặt vàng (Modal) hoặc Thêm/Gỡ đồ (Select ephemeral)
    H->>T: SetGold / ToggleItem (reset ConfirmA=false, ConfirmB=false)
    H-->>A: Sửa trực tiếp Embed chính (editTradeMessage)

    A->>H: Bấm Xác nhận
    H->>T: Confirm(A) -> (both=false)
    H-->>A: Cập nhật Embed chính ("chờ bên còn lại")

    B->>H: Bấm Xác nhận
    H->>T: Confirm(B) -> đặt Executing=true, (both=true)
    H->>DB: ExecuteTradeTx(...)
    alt DB thành công
        H->>T: MarkDone() & xóa khỏi map
        H->>DB: Cập nhật AchEventGold cho A và B
        H-->>B: Cập nhật Embed chính hoàn tất
    else DB thất bại
        H->>T: AbortExecution() (Executing=false, reset ConfirmA/B)
        H-->>B: Báo lỗi ephemeral & sửa Embed chính để 2 bên kiểm tra lại
    end
```

- **Điểm chống lừa đảo & chống dupe:**
  - Mọi thao tác sửa vàng (`SetGold`) hoặc thêm/bỏ đồ (`ToggleItem`) đều lập tức reset cả `ConfirmA` và `ConfirmB` về `false`.
  - Cờ `Executing` được set nguyên tử dưới `TradeState.mu` nên 2 cú click xác nhận gần như đồng thời không thể gọi `ExecuteTradeTx` hai lần.
  - Khi `IsExpired` được gọi trong cleanup loop, trade đang có `Executing = true` sẽ **không** bị xóa giữa chừng.
  - Toàn bộ thao tác luôn cập nhật về **1 tin nhắn giao dịch chính duy nhất** qua `editTradeMessage` (fallback sang `respondEmbed` nếu Discord edit lỗi).

### 6.11. Sàn giao dịch bất đồng bộ (`/market`)

File: [rpg_market.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_market.go)

- **5 subcommand:**
  - **`browse [page] [rarity] [search] [sort]`:** Trước khi query luôn gọi `ExpireMarketListingsTx` để dọn đơn hết hạn ngay lập tức. Hiển thị 6 đơn/trang (lấy `limit + 1` để biết có trang sau không). Hỗ trợ lọc theo độ hiếm, tìm kiếm (không phân biệt hoa thường trên `def.Name` hoặc `def.ID`, lọc bỏ ký tự `:` và cắt tối đa **40 byte** UTF-8 an toàn qua `sanitizeMarketSearch` để vừa `custom_id` 100 ký tự), sắp xếp (`newest` / `price_asc` / `price_desc`), và Select Menu **mua nhanh** ngay trên Embed.
  - **`list <price> [quantity]`:** Mở menu chọn vật phẩm chưa mặc (tối đa 25 mục). Nếu nhập `quantity > 0`, chỉ hiện các stack đủ số lượng và tách riêng `quantity` đó ra khỏi stack khi treo bán (`ListMarketItemQtyTx`). Thời hạn mặc định **7 ngày**.
  - **`buy <listing_id>`:** Mua theo ID (hoặc qua menu `quickbuy`). Gọi `BuyMarketListingTx` với thuế sàn **5%** (`sellerProceeds = price - floor(price * 0.05)`). Sau khi mua thành công cập nhật `AchEventGold` cho người bán.
  - **`mine`:** Gọi `ExpireMarketListingsTx` rồi liệt kê các đơn đang `active` của mình.
  - **`cancel <listing_id>`:** Hủy đơn của mình và hoàn trả nguyên trạng vật phẩm về túi đồ.

### 6.12. Bảng xếp hạng & Quản trị Hội (`/leaderboard`, `/guild`)

- **`/leaderboard [category]`** ([rpg_leaderboard.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_leaderboard.go)):
  - Tải tối đa 200 người chơi từ DB, tính đủ `computeFullEffectiveStats` (gồm Pet & Guild), tính `CombatPower`, sắp xếp theo `level` (tie-break bằng `power`), `power`, `gold`, hoặc `tower`, lấy **Top 10** kèm Danh hiệu đang đeo.
  - Có Select Menu đổi tiêu chí trực tiếp trên Embed.
- **`/guild <subcommand>`** ([rpg_guild.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/rpg_guild.go)):
  - `create`: phí **200 Vàng**, người tạo thành `leader`.
  - `info`: xem cấp hội, quỹ, buff chung (`+ATK/+DEF/+EXP%`), danh sách thành viên.
  - `list`: top 10 hội theo `level DESC, fund DESC`.
  - `join`: tìm theo tên không phân biệt hoa/thường (`LOWER(name)`), mỗi user chỉ thuộc 1 hội.
  - `leave`: `leader` không thể rời khi hội còn > 1 thành viên; nếu là thành viên cuối cùng rời sẽ **giải tán hội**.
  - `donate`: trừ vàng cá nhân, cộng `contributed`, cộng `fund`, và cộng `amount / 5` EXP Guild.
  - `raid`: xem mục [6.9](#69-world-boss--guild-raid-boss-guild-raid).
  - `kick` *(Chủ hội)*: đuổi thành viên khác (chặn tự đuổi leader).
  - `transfer` *(Chủ hội)*: chuyển role `leader` cho thành viên cùng hội.
  - `upgrade` *(Chủ hội)*: tiêu quỹ tối thiểu **10 Vàng**, chuyển thành EXP Guild theo tỉ lệ `10 Vàng = 5 EXP` (`amount / 2`).

---

## 7. Bảng lan truyền sự kiện (Quest / Achievement / Pet / Guild)

| Nguồn hành động | Quest Event | Achievement Event | Pet EXP | Guild Bonus |
|---|---|---|---|---|
| Thắng `/hunt` | `hunt_win (+1)` | `hunt_win (+1)`, `level` (HW), `gold` (HW) | `max(15, MonsterEXP / 3)` | `+EXPPct` |
| Thắng Boss `/dungeon` | `dungeon_clear (+1)` | `tower_floor` (HW), `level` (HW), `gold` (HW) | `+40` | `+EXPPct` |
| Hạ World Boss | — | `boss_last_hit (+1)` (last hit), `level` (HW), `gold` (HW) | `+60` | `+EXPPct` |
| Hạ Guild Raid | — | `boss_last_hit (+1)` (last hit), `level` (HW), `gold` (HW) | `+40` | `+EXPPct`, Hội `+150 EXP / +200 Quỹ` |
| Hoàn tất `/duel` *(>= 3 lượt & hết CD cặp)* | `duel_play (+1)` *(cả 2 bên)* | `duel_win (+1)` & `gold` (HW) *(người thắng)* | — | — |
| Mua `/shop` | `shop_buy (+1)` | — | — | — |
| Thử `/upgrade` | `upgrade_attempt (+1)` | — | — | — |
| Chế tạo `/craft` | — | `craft (+1)` | — | — |
| Chuyển chức `/advance` | — | `advance (1)` (HW) | — | — |
| Điểm danh `/daily` | — | `gold` (HW) | — | — |
| Bán `/inventory` | — | `gold` (HW) | — | — |
| Nhận thưởng `/quest` | — | `gold` (HW) | — | — |
| Hoàn tất `/trade` | — | `gold` (HW) *(cả 2 bên)* | — | — |
| Bán thành công `/market` | — | `gold` (HW) *(người bán)* | — | — |

*(HW = High-Water mark: giữ giá trị cao nhất thay vì cộng dồn.)*

---

## 8. Tổng hợp Cooldown, TTL, Chi phí & Giới hạn

| Hạng mục | Giá trị | Nơi lưu |
|---|---|---|
| Cooldown `/hunt` | `5 giây` | RAM (`cooldown.Manager`) |
| Cooldown `/dungeon` | `8 giây` | RAM (`cooldown.Manager`) |
| Cooldown đánh World Boss / Guild Raid | `6 giây / người` | RAM (`cooldown.Manager`) |
| Cooldown `/daily` | `3 giây` (reset thưởng `00:00 UTC`) | RAM + `players.last_daily_at` |
| Cooldown `/shop` buy, `/upgrade`, `/craft`, `/reforge` | `1 giây` | RAM (`cooldown.Manager`) |
| Cooldown `/guild raid` (tạo mới) | `60 phút / Guild` | SQLite (`player_cooldowns`) |
| Cooldown thưởng `/duel` | `10 phút / cặp người chơi` | SQLite (`player_cooldowns`) |
| TTL phiên `/hunt` | `5 phút` (gia hạn mỗi lượt) | RAM (`session.Manager`) |
| TTL phiên `/dungeon` | `10 phút` (gia hạn mỗi lượt) | RAM (`session.Manager`) |
| TTL phiên `/duel`, `/trade` | `10 phút` | RAM (`RPGHandler`) |
| TTL World Boss / Guild Raid | `45 phút` / `20 phút` | RAM (`RPGHandler`) |
| TTL đơn `/market` | `7 ngày` (quá hạn tự hoàn trả) | SQLite (`market_listings.expires_at`) |
| Chu kỳ cleanup nền | `1 phút` | `cooldown`, `session`, `social`, `market`, `player_cooldowns` |
| Chi phí Stamina `/hunt` / `/dungeon` | `10` / `15` (tối đa `100`, hồi `+1 / 5 phút`) | SQLite (`players`) |
| Chi phí lập Guild / Tái rèn `/reforge` | `200 Vàng` / `100 Vàng + 2 Đá CH` | SQLite |
| Thuế sàn `/market` | `5%` (trừ vào tiền người bán nhận) | `storage.MarketTaxRate` |
| Ngưỡng chống farm `/duel` | Tối thiểu `3 lượt` khi kết thúc | `rpg_duel.go` |
| Giới hạn phân trang Discord | Shop/Inv: `5/trang`, Market: `6/trang`, Reforge: `20 dòng / 25 menu`, Leaderboard: `Top 10` | `internal/commands` & `internal/rpg/ui` |

---

## 9. Module phụ (Legacy Job Search & `/ping`)

Các lệnh không thuộc gameplay RPG nhưng vẫn được đăng ký chung trong `commands.Registry`:
- **`/ping`** ([ping.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/ping.go)): kiểm tra độ trễ kết nối bot.
- **`/scan`, `/jobs`, `/stats`** ([scan.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/scan.go), [jobs.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/jobs.go), [stats.go](file:///d:/Newfolder/bot/bot-discord/internal/commands/stats.go)): gọi Python script tại `scripts/job_search/search.py` thông qua `internal/services/job_search.go` (có scheduler chạy hàng ngày theo `JOB_DAILY_TIMES` nếu cấu hình `DISCORD_JOB_CHANNEL_ID`). Tách biệt hoàn toàn với database `rpg.db`.
