package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"bot-discord/internal/services"
	"github.com/bwmarrin/discordgo"
)

// Scan returns the /scan slash command for triggering an immediate job search.
func Scan(jobSvc *services.JobSearchService, log *slog.Logger) Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "scan",
			Description: "Quét ngay tin tuyển dụng Intern/Fresher IT từ RSS & Search API",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "query",
					Description: "Từ khóa bổ sung (vd: golang, java, python)",
					Required:    false,
				},
				{
					Type:        discordgo.ApplicationCommandOptionBoolean,
					Name:        "dry_run",
					Description: "Chạy thử không lưu vào SQLite",
					Required:    false,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
			}); err != nil {
				log.Error("failed to defer /scan interaction", "error", err)
				return
			}

			var query string
			var dryRun bool
			for _, opt := range i.ApplicationCommandData().Options {
				switch opt.Name {
				case "query":
					query = opt.StringValue()
				case "dry_run":
					dryRun = opt.BoolValue()
				}
			}

			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()

				res, err := jobSvc.Scan(ctx, query, dryRun)
				if err != nil {
					msg := fmt.Sprintf("❌ Quét tin thất bại: `%v`", err)
					if errors.Is(err, services.ErrScanInProgress) {
						msg = "⏳ Bot đang chạy một lượt quét khác, vui lòng đợi lượt đó xong nhé!"
					}
					_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
						Content: &msg,
					})
					return
				}

				modeLabel := "Thực tế"
				if dryRun {
					modeLabel = "Dry-run (không lưu DB)"
				}
				summaryMsg := fmt.Sprintf(
					"✅ **Hoàn tất quét tin (%s)** | RSS: `%d` | Search: `%s` | AI: `%s`\n• Thu thập: **%d** | Trùng: **%d** | Lọc từ khóa: **%d** | AI loại: **%d** | **Tin mới: %d**",
					modeLabel,
					res.RSSCount,
					res.SearchProvider,
					res.AIProvider,
					res.Stats.Collected,
					res.Stats.AlreadySeen,
					res.Stats.FilteredOut,
					res.Stats.RejectedAI,
					len(res.Jobs),
				)

				_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
					Content: &summaryMsg,
				})

				const batchSize = 5
				for start := 0; start < len(res.Jobs); start += batchSize {
					end := start + batchSize
					if end > len(res.Jobs) {
						end = len(res.Jobs)
					}
					embeds := make([]*discordgo.MessageEmbed, 0, end-start)
					for _, job := range res.Jobs[start:end] {
						embeds = append(embeds, services.BuildJobEmbed(job))
					}
					if _, err := s.FollowupMessageCreate(i.Interaction, false, &discordgo.WebhookParams{
						Embeds: embeds,
					}); err != nil {
						log.Error("failed to send /scan followup embeds", "error", err)
					}
				}
			}()
		},
	}
}
