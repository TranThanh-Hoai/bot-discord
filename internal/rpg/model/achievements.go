package model

// AchievementEvent identifies actions that advance achievement progress.
type AchievementEvent string

const (
	AchEventHuntWin     AchievementEvent = "hunt_win"
	AchEventTowerFloor  AchievementEvent = "tower_floor"
	AchEventDuelWin     AchievementEvent = "duel_win"
	AchEventBossLastHit AchievementEvent = "boss_last_hit"
	AchEventCraft       AchievementEvent = "craft"
	AchEventAdvance     AchievementEvent = "advance"
	AchEventLevel       AchievementEvent = "level"
	AchEventGold        AchievementEvent = "gold"
)

// AchievementDef describes a permanent milestone granting rewards and an equippable display title.
type AchievementDef struct {
	ID            string
	Name          string
	Emoji         string
	Description   string
	Event         AchievementEvent
	Target        int
	IsHighWater   bool // true if progress is replaced with value (e.g., level, tower floor) rather than incremented
	RewardGold    int64
	RewardItemID  string
	RewardItemQty int
	Title         string
}

var achievementOrder = []string{
	"ach_first_hunt",
	"ach_slayer_25",
	"ach_level_10",
	"ach_tower_5",
	"ach_duel_5",
	"ach_crafter_3",
	"ach_advance",
	"ach_rich_2000",
	"ach_boss_slayer",
}

var achievements = map[string]AchievementDef{
	"ach_first_hunt": {
		ID:          "ach_first_hunt",
		Name:        "Bước Chân Đầu Tiên",
		Emoji:       "🌱",
		Description: "Chiến thắng trận /hunt đầu tiên.",
		Event:       AchEventHuntWin,
		Target:      1,
		RewardGold:  50,
		Title:       "Tân Thủ Phiêu Lưu",
	},
	"ach_slayer_25": {
		ID:            "ach_slayer_25",
		Name:          "Thợ Săn Lành Nghề",
		Emoji:         "⚔️",
		Description:   "Đánh bại 25 quái vật trong /hunt.",
		Event:         AchEventHuntWin,
		Target:        25,
		RewardGold:    300,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 3,
		Title:         "Thợ Săn Quái",
	},
	"ach_level_10": {
		ID:            "ach_level_10",
		Name:          "Trưởng Thành",
		Emoji:         "⭐",
		Description:   "Đạt cấp độ 10.",
		Event:         AchEventLevel,
		Target:        10,
		IsHighWater:   true,
		RewardGold:    250,
		RewardItemID:  "rare_essence",
		RewardItemQty: 1,
		Title:         "Chiến Binh Dày Dặn",
	},
	"ach_tower_5": {
		ID:            "ach_tower_5",
		Name:          "Chinh Phục Tòa Tháp",
		Emoji:         "🏰",
		Description:   "Vượt qua tầng 5 của Tháp Cổ Đại (/dungeon).",
		Event:         AchEventTowerFloor,
		Target:        5,
		IsHighWater:   true,
		RewardGold:    400,
		RewardItemID:  "rare_essence",
		RewardItemQty: 1,
		Title:         "Kẻ Vượt Tháp",
	},
	"ach_duel_5": {
		ID:          "ach_duel_5",
		Name:        "Đấu Sĩ Đỉnh Cao",
		Emoji:       "🥊",
		Description: "Chiến thắng 5 trận PvP (/duel).",
		Event:       AchEventDuelWin,
		Target:      5,
		RewardGold:  350,
		Title:       "Đấu Sĩ Bất Bại",
	},
	"ach_crafter_3": {
		ID:            "ach_crafter_3",
		Name:          "Nghệ Nhân Rèn Đúc",
		Emoji:         "🔨",
		Description:   "Chế tạo thành công 3 vật phẩm tại /craft.",
		Event:         AchEventCraft,
		Target:        3,
		RewardGold:    250,
		RewardItemID:  "protection_scroll",
		RewardItemQty: 1,
		Title:         "Bậc Thầy Chế Tác",
	},
	"ach_advance": {
		ID:            "ach_advance",
		Name:          "Thức Tỉnh Nghề Nghiệp",
		Emoji:         "🌟",
		Description:   "Chuyển chức thành công qua /advance.",
		Event:         AchEventAdvance,
		Target:        1,
		IsHighWater:   true,
		RewardGold:    300,
		RewardItemID:  "upgrade_stone",
		RewardItemQty: 3,
		Title:         "Kẻ Thức Tỉnh",
	},
	"ach_rich_2000": {
		ID:          "ach_rich_2000",
		Name:        "Thương Gia Phú Hào",
		Emoji:       "💰",
		Description: "Sở hữu từ 2,000 Vàng trở lên.",
		Event:       AchEventGold,
		Target:      2000,
		IsHighWater: true,
		RewardGold:  200,
		Title:       "Đại Phú Hào",
	},
	"ach_boss_slayer": {
		ID:            "ach_boss_slayer",
		Name:          "Đòn Kết Liễu Huyền Thoại",
		Emoji:         "👑",
		Description:   "Tung đòn Last Hit hạ gục World Boss hoặc Boss Guild.",
		Event:         AchEventBossLastHit,
		Target:        1,
		RewardGold:    500,
		RewardItemID:  "rare_essence",
		RewardItemQty: 2,
		Title:         "Kẻ Diệt Thần",
	},
}

// GetAchievement returns an achievement definition by ID.
func GetAchievement(id string) (AchievementDef, bool) {
	a, ok := achievements[id]
	return a, ok
}

// AllAchievements returns all achievements in display order.
func AllAchievements() []AchievementDef {
	out := make([]AchievementDef, 0, len(achievementOrder))
	for _, id := range achievementOrder {
		out = append(out, achievements[id])
	}
	return out
}

// AchievementsForEvent returns all achievements triggered by event.
func AchievementsForEvent(event AchievementEvent) []AchievementDef {
	var out []AchievementDef
	for _, id := range achievementOrder {
		a := achievements[id]
		if a.Event == event {
			out = append(out, a)
		}
	}
	return out
}
