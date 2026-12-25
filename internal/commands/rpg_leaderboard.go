package commands

import (
	"context"
	"sort"

	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/ui"
	"github.com/bwmarrin/discordgo"
)

func (h *RPGHandler) cmdLeaderboard() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "leaderboard",
			Description: "Xem bảng xếp hạng theo Level, Lực chiến, Vàng hoặc Tầng Tháp",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "category",
					Description: "Tiêu chí xếp hạng",
					Required:    false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Level", Value: "level"},
						{Name: "Lực chiến (Power)", Value: "power"},
						{Name: "Vàng (Gold)", Value: "gold"},
						{Name: "Tầng Tháp (Tower)", Value: "tower"},
					},
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			category := "level"
			for _, opt := range i.ApplicationCommandData().Options {
				if opt.Name == "category" {
					category = opt.StringValue()
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			entries, err := h.buildLeaderboard(ctx, category)
			if err != nil {
				h.log.Error("leaderboard: build failed", "error", err)
				h.respondEphemeral(s, i, "Không thể tải bảng xếp hạng.")
				return
			}
			embed, comps := ui.LeaderboardView(category, entries)
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleLeaderboardInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	vals := i.MessageComponentData().Values
	category := "level"
	if len(vals) > 0 {
		category = vals[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	entries, err := h.buildLeaderboard(ctx, category)
	if err != nil {
		h.respondEphemeral(s, i, "Không thể tải bảng xếp hạng.")
		return
	}
	embed, comps := ui.LeaderboardView(category, entries)
	h.updateMessage(s, i, embed, comps)
}

func (h *RPGHandler) buildLeaderboard(ctx context.Context, category string) ([]ui.LeaderboardEntry, error) {
	players, err := h.store.ListAllPlayers(ctx, 200)
	if err != nil {
		return nil, err
	}
	entries := make([]ui.LeaderboardEntry, 0, len(players))
	for _, p := range players {
		pCopy := p
		stats, _, _, err := h.computeFullEffectiveStats(ctx, &pCopy)
		if err != nil {
			eq, _ := h.store.GetEquippedItems(ctx, p.UserID)
			stats = engine.ComputeEffectiveStats(&pCopy, eq)
		}
		entries = append(entries, ui.LeaderboardEntry{
			Name:        p.Name,
			Class:       p.Class,
			ActiveTitle: p.ActiveTitle,
			Level:       p.Level,
			Gold:        p.Gold,
			Power:       engine.CombatPower(p, stats),
			TowerFloor:  p.TowerFloor,
			DuelWins:    p.DuelWins,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		switch category {
		case "power":
			return entries[i].Power > entries[j].Power
		case "gold":
			return entries[i].Gold > entries[j].Gold
		case "tower":
			return entries[i].TowerFloor > entries[j].TowerFloor
		default:
			if entries[i].Level != entries[j].Level {
				return entries[i].Level > entries[j].Level
			}
			return entries[i].Power > entries[j].Power
		}
	})
	if len(entries) > 10 {
		entries = entries[:10]
	}
	return entries, nil
}
