package model

// CraftIngredient specifies a required material and quantity for a crafting recipe.
type CraftIngredient struct {
	ItemID string
	Qty    int
}

// CraftRecipe describes a crafting blueprint turning materials and gold into an item.
type CraftRecipe struct {
	ID          string
	ResultID    string
	ResultQty   int
	Rarity      Rarity
	GoldCost    int64
	Ingredients []CraftIngredient
}

var recipeOrder = []string{
	"craft_protection_scroll",
	"craft_flame_blade",
	"craft_shadow_cloak",
	"craft_arcane_scepter",
	"craft_phoenix_ring",
	"craft_dragon_plate",
}

var recipes = map[string]CraftRecipe{
	"craft_protection_scroll": {
		ID:        "craft_protection_scroll",
		ResultID:  "protection_scroll",
		ResultQty: 1,
		Rarity:    RarityRare,
		GoldCost:  20,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 2},
		},
	},
	"craft_flame_blade": {
		ID:        "craft_flame_blade",
		ResultID:  "flame_blade",
		ResultQty: 1,
		Rarity:    RarityRare,
		GoldCost:  220,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 5},
			{ItemID: "rare_essence", Qty: 1},
		},
	},
	"craft_shadow_cloak": {
		ID:        "craft_shadow_cloak",
		ResultID:  "shadow_cloak",
		ResultQty: 1,
		Rarity:    RarityRare,
		GoldCost:  220,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 5},
			{ItemID: "rare_essence", Qty: 1},
		},
	},
	"craft_arcane_scepter": {
		ID:        "craft_arcane_scepter",
		ResultID:  "arcane_scepter",
		ResultQty: 1,
		Rarity:    RarityEpic,
		GoldCost:  380,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 8},
			{ItemID: "rare_essence", Qty: 2},
		},
	},
	"craft_phoenix_ring": {
		ID:        "craft_phoenix_ring",
		ResultID:  "phoenix_ring",
		ResultQty: 1,
		Rarity:    RarityEpic,
		GoldCost:  420,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 8},
			{ItemID: "rare_essence", Qty: 2},
		},
	},
	"craft_dragon_plate": {
		ID:        "craft_dragon_plate",
		ResultID:  "dragon_plate",
		ResultQty: 1,
		Rarity:    RarityLegendary,
		GoldCost:  650,
		Ingredients: []CraftIngredient{
			{ItemID: "upgrade_stone", Qty: 12},
			{ItemID: "rare_essence", Qty: 4},
		},
	},
}

// GetRecipe returns a crafting recipe by ID.
func GetRecipe(id string) (CraftRecipe, bool) {
	r, ok := recipes[id]
	return r, ok
}

// AllRecipes returns all crafting recipes in display order.
func AllRecipes() []CraftRecipe {
	out := make([]CraftRecipe, 0, len(recipeOrder))
	for _, id := range recipeOrder {
		out = append(out, recipes[id])
	}
	return out
}
