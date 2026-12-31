# bot-discord — Discord RPG & IT Job Assistant Bot (Go + Python)

Bot Discord đa năng viết bằng **Go** (`discordgo`) + **SQLite** pure-Go (`modernc.org/sqlite`), tích hợp:
1. **Hệ thống Game Nhập Vai (RPG)** đầy đủ chiều sâu (4 Class, 8 Subclass, Leo Tháp Roguelike, PvP, World Boss, Chợ `/market`, Hội `/guild` — xem chi tiết tại **[GUIDE.md](GUIDE.md)**).
2. **Trợ lý Tìm việc Intern / Fresher IT (`/job`)** thu thập song song từ RSS, GitHub `awesome-jobs/vietnam` & Search API, tự bóc tách trang JD thật (JSON-LD `JobPosting` & HTML), chấm điểm bằng AI, lọc tương tác trực tiếp trên Discord, sổ tay theo dõi ứng tuyển & AI tư vấn CV/Phỏng vấn.

## Tính năng chính

### 1. Game Nhập Vai (RPG)
- **Khởi đầu & Nhân vật:** Chọn 1 trong 4 Class (`Warrior`, `Mage`, `Assassin`, `Archer`), xem hồ sơ `/profile` trực quan với thanh HP/MP/EXP/Stamina, hồi Stamina thụ động.
- **Chiến đấu & Leo Tháp:** Săn quái theo lượt (`/hunt [zone]`), 4 kỹ năng/Class mở khóa theo cấp, hiệu ứng trạng thái (`Choáng`, `Độc`, `Thiêu đốt`, `Khiên`, `Hút máu`), leo Tháp Roguelike (`/dungeon`).
- **Trang bị & Kinh tế:** Độ hiếm 5 bậc (`Common` → `Legendary`) + substats ngẫu nhiên, cường hóa `+1..+10` (`/upgrade`), chế tạo (`/craft`), tái rèn (`/reforge`), bán & phân giải đồ (`/inventory`), mua số lượng `x1/x5/x10` (`/shop`), điểm danh streak (`/daily`), nhiệm vụ ngày/tuần (`/quest`).
- **Endgame & Cộng đồng:** Chuyển chức Lv.10+ (`/advance` — 8 subclass), Thành tựu & Danh hiệu (`/achievement`), Pet đồng hành (`/pet`), PvP theo lượt (`/duel`), World Boss tự động (`/boss status`), giao dịch 2 chiều (`/trade`), sàn giao dịch bất đồng bộ (`/market`), bảng xếp hạng (`/leaderboard`), Guild (`/guild`).

### 2. Trợ lý Tìm việc Intern / Fresher IT (`/job`)
- **Duyệt & Lọc tương tác (`/job list` / `/jobs`):** Truy vấn trực tiếp SQLite WAL phía Go (< 5ms, không bị nghẽn khi đang quét), lọc ngay bằng Select Menu theo **Tech Stack** (`Go`, `Python`, `Java`, `Node.js`, `.NET`, `Frontend`, `Mobile`, `Data/AI`, `DevOps`, `QA`), **Cấp bậc**, **Khu vực** (`Hà Nội`, `TP.HCM`, `Đà Nẵng`, `Remote`) và điểm AI.
- **Bóc tách JD sâu & Chống trùng đa sàn:** Tự tải trang JD lấy `schema.org/JobPosting` (Lương, Công ty, Hình thức làm việc, Hạn nộp), loại trang danh mục, lọc bài quá hạn và chống trùng chéo giữa TopDev / ITviec / LinkedIn / YBox / GitHub.
- **Sổ tay Ứng tuyển & AI Mentor (`/job saved`):** Lưu tin (`⭐ Lưu tin`), đánh dấu `📨 Đã Apply`, viết `📝 Ghi chú` cá nhân và bấm `🤖 Gợi ý CV & PV` để AI phân tích độ khớp hồ sơ, gợi ý chỉnh sửa CV & 3 câu hỏi phỏng vấn sát JD.
- **Báo cáo hằng ngày gom Thread & Cá nhân hóa (`/job subscribe`):** Tự động đăng 1 thẻ tổng hợp Top tin điểm cao và gom chi tiết vào **Discord Thread**, tự động tag hoặc gửi **DM riêng** cho thành viên có hồ sơ khớp.

## Cấu trúc thư mục

- `cmd/bot/`: Entry point (`main.go`).
- `internal/bot/`: Khởi tạo Discord session, SQLite RPG store & Job store, router, cooldown, session và background schedulers.
- `internal/commands/`: Slash commands RPG (`rpg_*.go`) & hệ thống Tìm việc IT tương tác (`job_handler.go`).
- `internal/interactions/`: Router cho Button / Select Menu / Modal (exact & longest-prefix match).
- `internal/storage/`: SQLite pure-Go cho cả RPG (`sqlite.go`, `migrations.go`, `*_repo.go`) và Job Search (`job_repo.go`).
- `internal/services/`: Cầu nối `JobSearchService` đọc trực tiếp `JobStore` và gọi Python worker cho tác vụ quét mạng / AI.
- `scripts/job_search/`: Python worker thu thập song song (`sources/`), bóc tách trang JD (`enricher.py`), lọc ngữ cảnh (`filters.py`) và AI Summarizer & CV Mentor (`summarizer.py`).

## Bắt đầu nhanh

1. Tạo file `.env` từ `.env.example` và điền `DISCORD_TOKEN` (cùng khóa Search/AI tùy chọn).
2. Chạy kiểm thử & build:
   ```powershell
   go test ./...
   py -m pytest scripts/job_search/tests
   go build ./cmd/bot
   ```
3. Chạy bot:
   ```powershell
   go run ./cmd/bot
   ```

## Danh sách lệnh Tìm việc IT

| Lệnh | Mô tả |
|---|---|
| `/job list` *(hoặc `/jobs`)* | Mở bảng tin tương tác có Select Menu lọc theo Stack, Cấp bậc, Khu vực & phân trang |
| `/job scan [query] [dry_run]` *(hoặc `/scan`)* | Quét tin mới ngay từ RSS, GitHub VN & Search API (có cooldown bảo vệ quota) |
| `/job saved [status]` | Xem sổ tay cá nhân các tin `⭐ Đã lưu` / `📨 Đã Apply` kèm ghi chú & AI Gợi ý CV |
| `/job subscribe` | Cài đặt nhận thông báo tự động (Thread hoặc DM) theo Stack/Khu vực & lưu tóm tắt CV |
| `/job stats` *(hoặc `/stats`)* | Xem thống kê nguồn tin, trùng chéo, lượt lưu & lịch báo cáo tự động |
| `/help [topic]` | Hướng dẫn đầy đủ cả 2 chuyên mục: **Game RPG** & **Tìm việc IT** |
