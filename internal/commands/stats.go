package commands

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"bot-discord/internal/config"
	"bot-discord/internal/services"
	"github.com/bwmarrin/discordgo"
)

// Stats returns the /stats slash command showing SQLite counts and daily schedule info.
func Stats(jobSvc *services.JobSearchService, cfg *config.Config, log *slog.Logger) Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "stats",
			Description: "Xem thống kê tin tuyển dụng đã quét và lịch báo tin hằng ngày",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
			}); err != nil {
				log.Error("failed to defer /stats interaction", "error", err)
				return
			}

			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()

				stats, err := jobSvc.Stats(ctx)
				if err != nil {
					msg := fmt.Sprintf("❌ Không lấy được thống kê: `%v`", err)
					_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
						Content: &msg,
					})
					return
				}

				scheduleText := "Chưa cấu hình"
				if cfg.JobChannelID != "" && len(cfg.JobDailyTimes) > 0 {
					nextRun, nextErr := services.NextScheduledRun(time.Now(), cfg.JobDailyTimes)
					nextStr := "N/A"
					if nextErr == nil {
						nextStr = nextRun.Format("02/01 15:04")
					}
					scheduleText = fmt.Sprintf(
						"Kênh <#%s> | Giờ: `%s` | Lần tới: `%s`",
						cfg.JobChannelID,
						strings.Join(cfg.JobDailyTimes, ", "),
						nextStr,
					)
				}

				msg := fmt.Sprintf(
					"📊 **Thống kê Job Search Bot**\n• Đã gửi Discord: **%d**\n• Bị lọc từ khóa: **%d**\n• AI đánh giá không phù hợp: **%d**\n• Tổng URL đã xử lý: **%d**\n• Lịch báo tin hằng ngày: %s",
					stats["notified"],
					stats["filtered_out"],
					stats["rejected_ai"],
					stats["total"],
					scheduleText,
				)
				_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
					Content: &msg,
				})
			}()
		},
	}
}
