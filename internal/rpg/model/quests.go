package model

// QuestPeriod identifies whether a quest resets daily or weekly.
type QuestPeriod string

const (
	QuestDaily  QuestPeriod = "daily"
	QuestWeekly QuestPeriod = "weekly"
)

// QuestEvent identifies the gameplay action that advances a quest.
type QuestEvent string

const (
	QuestEventHuntWin     QuestEvent = "hunt_win"
	QuestEventDungeonWin  QuestEvent = "dungeon_clear"
	QuestEventUpgrade     QuestEvent = "upgrade_attempt"
	QuestEventShopBuy     QuestEvent = "shop_buy"
	QuestEventDuelPlay    QuestEvent = "duel_play"
)

// QuestDef defines a static daily or weekly quest template.
type QuestDef struct {
	ID            string
	Title         string
	Description   string
	Period        QuestPeriod
	Event         QuestEvent
	Target        int
	RewardGold    int64
	RewardItemID  string
	RewardItemQty int
}

var questOrder = []string{
	"daily_hunt_3",
	"daily_shop_1",
	"daily_upgrade_1",
	"daily_duel_1",
	"weekly_hunt_15",
	"weekly_dungeon_2",
	"weekly_upgrade_3",
}

var quests = map[string]QuestDef{
	"daily_hunt_3": {
		ID:            "daily_hunt_3",
		Title:         "Thợ Săn Chăm Chỉ",
		Description:   "Đánh bại 3 quái vật trong `/hunt`.",
		Period:        QuestDaily,
		Event:         QuestEventHuntWin,
		Target:        3,
		RewardGold:    120,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 1,
	},
	"daily_shop_1": {
		ID:            "daily_shop_1",
		Title:         "Khách Hàng Thân Thiết",
		Description:   "Mua 1 vật phẩm bất kỳ tại `/shop`.",
		Period:        QuestDaily,
		Event:         QuestEventShopBuy,
		Target:        1,
		RewardGold:    60,
		RewardItemID:  "hp_potion_small",
		RewardItemQty: 2,
	},
	"daily_upgrade_1": {
		ID:            "daily_upgrade_1",
		Title:         "Thợ Rèn Tập Sự",
		Description:   "Thử cường hóa trang bị 1 lần tại `/upgrade`.",
		Period:        QuestDaily,
		Event:         QuestEventUpgrade,
		Target:        1,
		RewardGold:    80,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 1,
	},
	"daily_duel_1": {
		ID:            "daily_duel_1",
		Title:         "Đấu Trường Rực Lửa",
		Description:   "Hoàn thành 1 trận PvP `/duel` hợp lệ.",
		Period:        QuestDaily,
		Event:         QuestEventDuelPlay,
		Target:        1,
		RewardGold:    100,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 1,
	},
	"weekly_hunt_15": {
		ID:            "weekly_hunt_15",
		Title:         "Kẻ Diệt Quái Tuần",
		Description:   "Đánh bại 15 quái vật trong `/hunt`.",
		Period:        QuestWeekly,
		Event:         QuestEventHuntWin,
		Target:        15,
		RewardGold:    450,
		RewardItemID:  "protection_scroll",
		RewardItemQty: 1,
	},
	"weekly_dungeon_2": {
		ID:            "weekly_dungeon_2",
		Title:         "Chinh Phục Tòa Tháp",
		Description:   "Vượt qua 2 tầng Tháp tại `/dungeon`.",
		Period:        QuestWeekly,
		Event:         QuestEventDungeonWin,
		Target:        2,
		RewardGold:    500,
		RewardItemID:  "rare_essence",
		RewardItemQty: 1,
	},
	"weekly_upgrade_3": {
		ID:            "weekly_upgrade_3",
		Title:         "Bậc Thầy Lò Rèn",
		Description:   "Cường hóa trang bị 3 lần tại `/upgrade`.",
		Period:        QuestWeekly,
		Event:         QuestEventUpgrade,
		Target:        3,
		RewardGold:    350,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 3,
	},
}

// GetQuest returns a quest definition by ID.
func GetQuest(id string) (QuestDef, bool) {
	q, ok := quests[id]
	return q, ok
}

// AllQuests returns all defined quests in canonical order.
func AllQuests() []QuestDef {
	out := make([]QuestDef, 0, len(questOrder))
	for _, id := range questOrder {
		out = append(out, quests[id])
	}
	return out
}

// QuestsForEvent returns all quests triggered by the given gameplay event.
func QuestsForEvent(event QuestEvent) []QuestDef {
	var out []QuestDef
	for _, id := range questOrder {
		q := quests[id]
		if q.Event == event {
			out = append(out, q)
		}
	}
	return out
}
