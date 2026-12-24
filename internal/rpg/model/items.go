package model

// ItemCategory groups items by behavior.
type ItemCategory string

const (
	ItemConsumable ItemCategory = "consumable"
	ItemWeapon     ItemCategory = "weapon"
	ItemArmor      ItemCategory = "armor"
	ItemAccessory  ItemCategory = "accessory"
)

// EquipSlot defines which equipment slot an item occupies (empty for consumables).
type EquipSlot string

const (
	SlotNone      EquipSlot = ""
	SlotWeapon    EquipSlot = "weapon"
	SlotArmor     EquipSlot = "armor"
	SlotAccessory EquipSlot = "accessory"
)

// Rarity represents item tier.
type Rarity string

const (
	RarityCommon    Rarity = "common"
	RarityUncommon  Rarity = "uncommon"
	RarityRare      Rarity = "rare"
	RarityEpic      Rarity = "epic"
	RarityLegendary Rarity = "legendary"
)

// ItemDef defines static properties of an RPG item.
type ItemDef struct {
	ID             string
	Name           string
	Emoji          string
	Description    string
	Category       ItemCategory
	Slot           EquipSlot
	Rarity         Rarity
	BuyPrice       int64
	SellPrice      int64
	ShopListed     bool
	MinLevel       int
	Stackable      bool
	HealHP         int
	HealMP         int
	RestoreStamina int
	BonusHP        int
	BonusMP        int
	BonusATK       int
	BonusDEF       int
	BonusCrit      float64
}

// IsEquipment returns true if the item can be equipped in a gear slot.
func (d ItemDef) IsEquipment() bool {
	return d.Slot != SlotNone
}

// IsConsumable returns true if the item is a usable consumable.
func (d ItemDef) IsConsumable() bool {
	return d.Category == ItemConsumable
}

var itemOrder = []string{
	// Consumables
	"hp_potion_small",
	"hp_potion_medium",
	"mp_potion_small",
	"mp_potion_medium",
	"stamina_bread",
	// Weapons
	"wooden_sword",
	"apprentice_staff",
	"hunter_bow",
	"iron_blade",
	"shadow_dagger",
	// Armor
	"cloth_tunic",
	"leather_armor",
	"iron_plate",
	// Accessories
	"lucky_charm",
	"mana_ring",
}

var items = map[string]ItemDef{
	"hp_potion_small": {
		ID:          "hp_potion_small",
		Name:        "Bình Máu Nhỏ",
		Emoji:       "🧪",
		Description: "Hồi phục 50 HP ngay lập tức.",
		Category:    ItemConsumable,
		Slot:        SlotNone,
		Rarity:      RarityCommon,
		BuyPrice:    25,
		SellPrice:   10,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   true,
		HealHP:      50,
	},
	"hp_potion_medium": {
		ID:          "hp_potion_medium",
		Name:        "Bình Máu Trung",
		Emoji:       "🩸",
		Description: "Hồi phục 120 HP ngay lập tức.",
		Category:    ItemConsumable,
		Slot:        SlotNone,
		Rarity:      RarityUncommon,
		BuyPrice:    65,
		SellPrice:   25,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   true,
		HealHP:      120,
	},
	"mp_potion_small": {
		ID:          "mp_potion_small",
		Name:        "Bình Mana Nhỏ",
		Emoji:       "💧",
		Description: "Hồi phục 35 MP ngay lập tức.",
		Category:    ItemConsumable,
		Slot:        SlotNone,
		Rarity:      RarityCommon,
		BuyPrice:    25,
		SellPrice:   10,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   true,
		HealMP:      35,
	},
	"mp_potion_medium": {
		ID:          "mp_potion_medium",
		Name:        "Bình Mana Trung",
		Emoji:       "🔷",
		Description: "Hồi phục 80 MP ngay lập tức.",
		Category:    ItemConsumable,
		Slot:        SlotNone,
		Rarity:      RarityUncommon,
		BuyPrice:    60,
		SellPrice:   25,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   true,
		HealMP:      80,
	},
	"stamina_bread": {
		ID:             "stamina_bread",
		Name:           "Bánh Mì Hành Quân",
		Emoji:          "🍞",
		Description:    "Hồi phục 30 Stamina để tiếp tục săn quái.",
		Category:       ItemConsumable,
		Slot:           SlotNone,
		Rarity:         RarityCommon,
		BuyPrice:       40,
		SellPrice:      15,
		ShopListed:     true,
		MinLevel:       1,
		Stackable:      true,
		RestoreStamina: 30,
	},
	"wooden_sword": {
		ID:          "wooden_sword",
		Name:        "Kiếm Gỗ",
		Emoji:       "🗡️",
		Description: "Vũ khí tập sự đơn giản nhưng chắc tay.",
		Category:    ItemWeapon,
		Slot:        SlotWeapon,
		Rarity:      RarityCommon,
		BuyPrice:    50,
		SellPrice:   20,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   false,
		BonusATK:    4,
	},
	"apprentice_staff": {
		ID:          "apprentice_staff",
		Name:        "Trượng Tập Sự",
		Emoji:       "🪄",
		Description: "Cây trượng khảm đá ma lực cơ bản.",
		Category:    ItemWeapon,
		Slot:        SlotWeapon,
		Rarity:      RarityCommon,
		BuyPrice:    60,
		SellPrice:   25,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   false,
		BonusATK:    5,
		BonusMP:     15,
	},
	"hunter_bow": {
		ID:          "hunter_bow",
		Name:        "Cung Thợ Săn",
		Emoji:       "🏹",
		Description: "Cung nhẹ giúp tăng sức tấn công và độ chính xác.",
		Category:    ItemWeapon,
		Slot:        SlotWeapon,
		Rarity:      RarityUncommon,
		BuyPrice:    140,
		SellPrice:   60,
		ShopListed:  true,
		MinLevel:    2,
		Stackable:   false,
		BonusATK:    7,
		BonusCrit:   0.04,
	},
	"iron_blade": {
		ID:          "iron_blade",
		Name:        "Kiếm Sắt",
		Emoji:       "⚔️",
		Description: "Thanh kiếm rèn từ sắt tinh luyện, sắc bén bền bỉ.",
		Category:    ItemWeapon,
		Slot:        SlotWeapon,
		Rarity:      RarityUncommon,
		BuyPrice:    160,
		SellPrice:   70,
		ShopListed:  true,
		MinLevel:    3,
		Stackable:   false,
		BonusATK:    9,
		BonusCrit:   0.02,
	},
	"shadow_dagger": {
		ID:          "shadow_dagger",
		Name:        "Dao Găm Bóng Đêm",
		Emoji:       "🔪",
		Description: "Lưỡi dao mỏng nhẹ chuyên tung đòn chí mạng.",
		Category:    ItemWeapon,
		Slot:        SlotWeapon,
		Rarity:      RarityUncommon,
		BuyPrice:    180,
		SellPrice:   80,
		ShopListed:  true,
		MinLevel:    3,
		Stackable:   false,
		BonusATK:    8,
		BonusCrit:   0.06,
	},
	"cloth_tunic": {
		ID:          "cloth_tunic",
		Name:        "Áo Vải Sơ Cấp",
		Emoji:       "👕",
		Description: "Trang phục bảo hộ cơ bản cho tân thủ.",
		Category:    ItemArmor,
		Slot:        SlotArmor,
		Rarity:      RarityCommon,
		BuyPrice:    55,
		SellPrice:   22,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   false,
		BonusHP:     20,
		BonusDEF:    3,
	},
	"leather_armor": {
		ID:          "leather_armor",
		Name:        "Giáp Da",
		Emoji:       "🦺",
		Description: "Giáp da thú dẻo dai giúp giảm sát thương tốt.",
		Category:    ItemArmor,
		Slot:        SlotArmor,
		Rarity:      RarityUncommon,
		BuyPrice:    145,
		SellPrice:   65,
		ShopListed:  true,
		MinLevel:    2,
		Stackable:   false,
		BonusHP:     35,
		BonusDEF:    6,
	},
	"iron_plate": {
		ID:          "iron_plate",
		Name:        "Giáp Sắt",
		Emoji:       "🛡️",
		Description: "Bộ giáp sắt nặng bảo vệ toàn diện trong giao tranh.",
		Category:    ItemArmor,
		Slot:        SlotArmor,
		Rarity:      RarityRare,
		BuyPrice:    280,
		SellPrice:   125,
		ShopListed:  true,
		MinLevel:    4,
		Stackable:   false,
		BonusHP:     60,
		BonusDEF:    11,
	},
	"lucky_charm": {
		ID:          "lucky_charm",
		Name:        "Bùa May Mắn",
		Emoji:       "🍀",
		Description: "Phụ kiện nhỏ giúp gia tăng tỉ lệ chí mạng.",
		Category:    ItemAccessory,
		Slot:        SlotAccessory,
		Rarity:      RarityUncommon,
		BuyPrice:    120,
		SellPrice:   50,
		ShopListed:  true,
		MinLevel:    1,
		Stackable:   false,
		BonusHP:     10,
		BonusCrit:   0.05,
	},
	"mana_ring": {
		ID:          "mana_ring",
		Name:        "Nhẫn Ma Pháp",
		Emoji:       "💍",
		Description: "Chiếc nhẫn tích tụ năng lượng giúp tăng MP và ATK.",
		Category:    ItemAccessory,
		Slot:        SlotAccessory,
		Rarity:      RarityUncommon,
		BuyPrice:    150,
		SellPrice:   65,
		ShopListed:  true,
		MinLevel:    2,
		Stackable:   false,
		BonusMP:     25,
		BonusATK:    3,
	},
}

// GetItem returns the item definition by ID.
func GetItem(id string) (ItemDef, bool) {
	item, ok := items[id]
	return item, ok
}

// AllItems returns all defined items in canonical order.
func AllItems() []ItemDef {
	out := make([]ItemDef, 0, len(itemOrder))
	for _, id := range itemOrder {
		out = append(out, items[id])
	}
	return out
}

// ShopItems returns all items currently listed for sale in the shop.
func ShopItems() []ItemDef {
	out := make([]ItemDef, 0, len(itemOrder))
	for _, id := range itemOrder {
		item := items[id]
		if item.ShopListed {
			out = append(out, item)
		}
	}
	return out
}

// ItemIDsBySlot returns all item IDs that occupy the given equipment slot.
func ItemIDsBySlot(slot EquipSlot) []string {
	if slot == SlotNone {
		return nil
	}
	var out []string
	for _, id := range itemOrder {
		if items[id].Slot == slot {
			out = append(out, id)
		}
	}
	return out
}
