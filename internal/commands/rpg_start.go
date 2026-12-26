package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/engine"
	"bot-discord/internal/rpg/model"
	"bot-discord/internal/rpg/ui"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

var errPlayerAlreadyExists = errors.New("player already exists")

func (h *RPGHandler) cmdStart() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "start",
			Description: "Tạo nhân vật RPG mới và bắt đầu cuộc phiêu lưu",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			user := interactionUser(i)
			if user == nil {
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
			defer cancel()

			existing, err := h.store.GetPlayer(ctx, user.ID)
			if err == nil && existing != nil {
				h.respondEphemeral(s, i, fmt.Sprintf("Bạn đã có nhân vật **%s** (Lv.%d)! Dùng `/profile` để xem hồ sơ.", existing.Name, existing.Level))
				return
			}
			if err != nil && !errors.Is(err, storage.ErrNotFound) {
				h.log.Error("start: check existing player failed", "user_id", user.ID, "error", err)
				h.respondEphemeral(s, i, "Có lỗi xảy ra khi kiểm tra dữ liệu nhân vật. Vui lòng thử lại sau.")
				return
			}

			embed, comps := ui.StartClassSelectView(user.ID)
			h.respondEmbed(s, i, embed, comps)
		},
	}
}

func (h *RPGHandler) handleStartClassSelect(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:start:class:<userID>
	if len(parts) != 4 {
		h.respondEphemeral(s, i, "Tương tác không hợp lệ.")
		return
	}
	if parts[3] != user.ID {
		h.respondEphemeral(s, i, "Menu này thuộc về người chơi khác! Hãy dùng `/start` để tạo nhân vật của riêng bạn.")
		return
	}
	if len(data.Values) == 0 {
		h.respondEphemeral(s, i, "Vui lòng chọn một Class.")
		return
	}

	classDef, ok := model.GetClass(model.ClassID(data.Values[0]))
	if !ok {
		h.respondEphemeral(s, i, "Class không hợp lệ.")
		return
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: ui.StartNameModal(user.ID, classDef),
	}); err != nil {
		h.log.Error("start: failed to open name modal", "user_id", user.ID, "error", err)
	}
}

func (h *RPGHandler) handleStartModalSubmit(s *discordgo.Session, i *discordgo.InteractionCreate) {
	user := interactionUser(i)
	if user == nil {
		return
	}

	data := i.ModalSubmitData()
	parts := interactions.ParseCustomID(data.CustomID)
	// Expected: rpg:start:modal:<userID>:<classID>
	if len(parts) != 5 || parts[3] != user.ID {
		h.respondEphemeral(s, i, "Biểu mẫu tạo nhân vật không hợp lệ.")
		return
	}

	classID := model.ClassID(parts[4])
	charName := extractModalTextInput(data.Components, "character_name")

	ctx, cancel := context.WithTimeout(context.Background(), rpgRequestTimeout)
	defer cancel()

	player, classDef, err := h.createCharacter(ctx, user.ID, charName, classID)
	if err != nil {
		if errors.Is(err, errPlayerAlreadyExists) {
			h.respondEphemeral(s, i, "Bạn đã có nhân vật rồi! Dùng `/profile` để xem.")
			return
		}
		h.respondEphemeral(s, i, fmt.Sprintf("Không thể tạo nhân vật: %s", err.Error()))
		return
	}

	if i.Message != nil && i.Message.ChannelID != "" && i.Message.ID != "" {
		disabledComps := []discordgo.MessageComponent{}
		_, _ = s.ChannelMessageEditComplex(&discordgo.MessageEdit{
			Channel:    i.Message.ChannelID,
			ID:         i.Message.ID,
			Components: &disabledComps,
		})
	}
	h.respondEmbed(s, i, ui.WelcomeEmbed(player, classDef), nil)
}

func (h *RPGHandler) createCharacter(
	ctx context.Context,
	userID string,
	name string,
	classID model.ClassID,
) (*storage.Player, model.ClassDef, error) {
	if _, err := h.store.GetPlayer(ctx, userID); err == nil {
		return nil, model.ClassDef{}, errPlayerAlreadyExists
	} else if !errors.Is(err, storage.ErrNotFound) {
		return nil, model.ClassDef{}, err
	}

	player, err := engine.NewPlayer(userID, name, classID)
	if err != nil {
		return nil, model.ClassDef{}, err
	}

	if err := h.store.CreatePlayer(ctx, player); err != nil {
		return nil, model.ClassDef{}, err
	}

	// Grant starter potions so new players can heal immediately in /hunt or test /inventory.
	if _, err := h.store.AddItem(ctx, userID, "hp_potion_small", 2, true, string(model.RarityCommon)); err != nil {
		h.log.Warn("start: failed to add starter hp potions", "user_id", userID, "error", err)
	}
	if _, err := h.store.AddItem(ctx, userID, "mp_potion_small", 1, true, string(model.RarityCommon)); err != nil {
		h.log.Warn("start: failed to add starter mp potion", "user_id", userID, "error", err)
	}

	classDef, _ := model.GetClass(classID)
	return player, classDef, nil
}

func extractModalTextInput(components []discordgo.MessageComponent, customID string) string {
	for _, row := range components {
		var inner []discordgo.MessageComponent
		switch r := row.(type) {
		case *discordgo.ActionsRow:
			inner = r.Components
		case discordgo.ActionsRow:
			inner = r.Components
		}
		for _, comp := range inner {
			switch ti := comp.(type) {
			case *discordgo.TextInput:
				if ti.CustomID == customID {
					return strings.TrimSpace(ti.Value)
				}
			case discordgo.TextInput:
				if ti.CustomID == customID {
					return strings.TrimSpace(ti.Value)
				}
			}
		}
	}
	return ""
}
