package commands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"bot-discord/internal/services"
	"github.com/bwmarrin/discordgo"
)

// Jobs returns the /jobs slash command to list recently saved IT jobs.
func Jobs(jobSvc *services.JobSearchService, log *slog.Logger) Command {
	minVal := 1.0
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "jobs",
			Description: "Xem các tin Intern/Fresher IT mới nhất đã lưu",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionInteger,
					Name:        "limit",
					Description: "Số lượng tin hiển thị (1-10, mặc định 5)",
					Required:    false,
					MinValue:    &minVal,
					MaxValue:    10,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
			}); err != nil {
				log.Error("failed to defer /jobs interaction", "error", err)
				return
			}

			limit := 5
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "limit" {
					limit = int(opt.IntValue())
				}
			}

			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()

				jobs, err := jobSvc.Recent(ctx, limit)
				if err != nil {
					msg := fmt.Sprintf("❌ Không đọc được danh sách tin: `%v`", err)
					_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
						Content: &msg,
					})
					return
				}

				if len(jobs) == 0 {
					msg := "📭 Chưa có tin nào được lưu trong SQLite. Hãy chạy `/scan` trước."
					_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
						Content: &msg,
					})
					return
				}

				embeds := make([]*discordgo.MessageEmbed, 0, len(jobs))
				for _, job := range jobs {
					embeds = append(embeds, services.BuildJobEmbed(job))
				}
				msg := fmt.Sprintf("📋 **%d tin Intern/Fresher IT gần nhất:**", len(jobs))
				_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
					Content: &msg,
					Embeds:  &embeds,
				})
			}()
		},
	}
}
