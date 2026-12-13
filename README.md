# bot-discord

Bot Discord viết bằng Go (`discordgo`) kết hợp Python AI/Search worker (`scripts/job_search/`) để săn tin tuyển dụng **Intern / Fresher IT** và báo tin hằng ngày về Discord.

## Cấu trúc thư mục

- `cmd/bot/`: Entry point của ứng dụng (`main.go`).
- `internal/bot/`: Khởi tạo Discord session, command registry và bộ lập lịch báo tin hằng ngày.
- `internal/commands/`: Slash commands (`/ping`, `/scan`, `/jobs`, `/stats`).
- `internal/config/`: Đọc và validate biến môi trường từ `.env`.
- `internal/handlers/`: Xử lý các sự kiện từ Discord Gateway (`Ready`, `InteractionCreate`).
- `internal/services/`: `JobSearchService` kết nối Go bot với Python worker và dựng Discord Embed.
- `scripts/job_search/`: Python worker thu thập Google Alerts RSS & Search API, lọc trùng SQLite (`jobs.db`) và tóm tắt JD bằng Gemini / OpenAI.

## Bắt đầu nhanh

1. Cập nhật file `.env` dựa trên `.env.example`:
   - Giữ nguyên `DISCORD_TOKEN` của bạn.
   - Điền `DISCORD_JOB_CHANNEL_ID` (ID kênh nhận tin tự động hằng ngày).
   - Điền `GOOGLE_ALERTS_RSS_URLS` và/hoặc 1 Search API key (`SERPER_API_KEY`, `TAVILY_API_KEY`, hoặc `GOOGLE_CSE_API_KEY` + `GOOGLE_CSE_CX`).
   - (Tùy chọn) Điền `GEMINI_API_KEY` hoặc `OPENAI_API_KEY` để AI tóm tắt JD.
2. Cài thư viện Python (nếu chưa có):
   ```powershell
   py -m pip install -r scripts/job_search/requirements.txt
   ```
3. Chạy bot Discord:
   ```powershell
   go run ./cmd/bot
   ```

## Slash Commands trên Discord

- `/ping`: Kiểm tra bot hoạt động.
- `/scan [query] [dry_run]`: Quét ngay tin mới (có thể lọc thêm từ khóa như `golang`, `java`, `python`).
- `/jobs [limit]`: Xem các tin mới nhất đã lưu trong SQLite.
- `/stats`: Xem thống kê tin đã quét và giờ chạy báo cáo hằng ngày tiếp theo.
