package model

import (
	"encoding/json"
	"fmt"
)

// RarityInfo describes display metadata and stat scaling for an item rarity tier.
type RarityInfo struct {
	ID             Rarity
	Name           string
	Emoji          string
	Color          int
	StatMultiplier float64
	SubstatCount   int
	Order          int
}

var rarities = map[Rarity]RarityInfo{
	RarityCommon: {
		ID:             RarityCommon,
		Name:           "Common",
		Emoji:          "⚪",
		Color:          0x95A5A6,
		StatMultiplier: 1.00,
		SubstatCount:   0,
		Order:          1,
	},
	RarityUncommon: {
		ID:             RarityUncommon,
		Name:           "Uncommon",
		Emoji:          "🟢",
		Color:          0x2ECC71,
		StatMultiplier: 1.15,
		SubstatCount:   1,
		Order:          2,
	},
	RarityRare: {
		ID:             RarityRare,
		Name:           "Rare",
		Emoji:          "🔵",
		Color:          0x3498DB,
		StatMultiplier: 1.35,
		SubstatCount:   2,
		Order:          3,
	},
	RarityEpic: {
		ID:             RarityEpic,
		Name:           "Epic",
		Emoji:          "🟣",
		Color:          0x9B59B6,
		StatMultiplier: 1.60,
		SubstatCount:   3,
		Order:          4,
	},
	RarityLegendary: {
		ID:             RarityLegendary,
		Name:           "Legendary",
		Emoji:          "🟠",
		Color:          0xE67E22,
		StatMultiplier: 2.00,
		SubstatCount:   4,
		Order:          5,
	},
}

// GetRarityInfo returns rarity scaling/display info, defaulting to Common if unknown.
func GetRarityInfo(r Rarity) RarityInfo {
	if info, ok := rarities[r]; ok {
		return info
	}
	return rarities[RarityCommon]
}

// ItemSubstats holds random bonus stat rolls stored in inventory_items.metadata_json.
type ItemSubstats struct {
	HP   int     `json:"hp,omitempty"`
	MP   int     `json:"mp,omitempty"`
	ATK  int     `json:"atk,omitempty"`
	DEF  int     `json:"def,omitempty"`
	Crit float64 `json:"crit,omitempty"`
}

// ItemMetadata is the JSON payload persisted in inventory_items.metadata_json.
type ItemMetadata struct {
	Substats ItemSubstats `json:"substats,omitempty"`
}

// ParseItemMetadata decodes metadata_json safely, returning an empty struct on blank/invalid JSON.
func ParseItemMetadata(raw string) ItemMetadata {
	if raw == "" || raw == "{}" {
		return ItemMetadata{}
	}
	var meta ItemMetadata
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return ItemMetadata{}
	}
	return meta
}

// Marshal encodes ItemMetadata into JSON string.
func (m ItemMetadata) Marshal() string {
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Summary formats non-zero substats as a short readable string.
func (s ItemSubstats) Summary() string {
	out := ""
	appendPart := func(part string) {
		if out != "" {
			out += ", "
		}
		out += part
	}
	if s.HP > 0 {
		appendPart(fmt.Sprintf("+%d HP", s.HP))
	}
	if s.MP > 0 {
		appendPart(fmt.Sprintf("+%d MP", s.MP))
	}
	if s.ATK > 0 {
		appendPart(fmt.Sprintf("+%d ATK", s.ATK))
	}
	if s.DEF > 0 {
		appendPart(fmt.Sprintf("+%d DEF", s.DEF))
	}
	if s.Crit > 0 {
		appendPart(fmt.Sprintf("+%.1f%% CRIT", s.Crit*100))
	}
	return out
}
