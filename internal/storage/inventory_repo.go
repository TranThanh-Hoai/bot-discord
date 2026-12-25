package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrInsufficientGold is returned when a player does not have enough gold for a purchase.
	ErrInsufficientGold = errors.New("insufficient gold")
	// ErrInsufficientQuantity is returned when attempting to remove more items than owned.
	ErrInsufficientQuantity = errors.New("insufficient item quantity")
)

// InventoryItem represents a single row in the inventory_items table.
type InventoryItem struct {
	ID           int64
	UserID       string
	ItemID       string
	Quantity     int
	Equipped     bool
	UpgradeLevel int
	Rarity       string
	MetadataJSON string
	CreatedAt    time.Time
}

// AddItem adds qty of itemID to a player's inventory.
// Stackable items increment an existing unequipped stack; non-stackable items create separate rows.
func (s *Store) AddItem(
	ctx context.Context,
	userID, itemID string,
	qty int,
	stackable bool,
	rarity string,
) (*InventoryItem, error) {
	return s.AddItemWithMeta(ctx, userID, itemID, qty, stackable, rarity, "{}")
}

// AddItemWithMeta adds qty of itemID to a player's inventory with explicit metadata JSON.
func (s *Store) AddItemWithMeta(
	ctx context.Context,
	userID, itemID string,
	qty int,
	stackable bool,
	rarity string,
	metadataJSON string,
) (*InventoryItem, error) {
	if qty <= 0 {
		return nil, fmt.Errorf("quantity must be positive, got %d", qty)
	}
	if rarity == "" {
		rarity = "common"
	}
	if metadataJSON == "" {
		metadataJSON = "{}"
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin add item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	item, err := addItemTx(ctx, tx, userID, itemID, qty, stackable, rarity, metadataJSON)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit add item tx: %w", err)
	}
	return item, nil
}

func addItemTx(
	ctx context.Context,
	tx *sql.Tx,
	userID, itemID string,
	qty int,
	stackable bool,
	rarity string,
	metadataJSON string,
) (*InventoryItem, error) {
	if metadataJSON == "" {
		metadataJSON = "{}"
	}
	if stackable {
		var existingID int64
		var existingQty int
		err := tx.QueryRowContext(
			ctx,
			`SELECT id, quantity FROM inventory_items WHERE user_id = ? AND item_id = ? AND equipped = 0 ORDER BY id ASC LIMIT 1`,
			userID, itemID,
		).Scan(&existingID, &existingQty)
		if err == nil {
			newQty := existingQty + qty
			if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET quantity = ? WHERE id = ?`, newQty, existingID); err != nil {
				return nil, fmt.Errorf("increment inventory stack %d: %w", existingID, err)
			}
			return getInventoryItemTx(ctx, tx, userID, existingID)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("query existing stack for %q/%q: %w", userID, itemID, err)
		}

		res, err := tx.ExecContext(
			ctx,
			`INSERT INTO inventory_items (user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json) VALUES (?, ?, ?, 0, 0, ?, ?)`,
			userID, itemID, qty, rarity, metadataJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("insert stackable item %q: %w", itemID, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("last insert id: %w", err)
		}
		return getInventoryItemTx(ctx, tx, userID, id)
	}

	var lastID int64
	for i := 0; i < qty; i++ {
		res, err := tx.ExecContext(
			ctx,
			`INSERT INTO inventory_items (user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json) VALUES (?, ?, 1, 0, 0, ?, ?)`,
			userID, itemID, rarity, metadataJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("insert non-stackable item %q: %w", itemID, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("last insert id: %w", err)
		}
		lastID = id
	}
	return getInventoryItemTx(ctx, tx, userID, lastID)
}

// GetInventory returns all inventory items owned by userID, equipped items first.
func (s *Store) GetInventory(ctx context.Context, userID string) ([]InventoryItem, error) {
	const query = `
SELECT id, user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json, created_at
FROM inventory_items
WHERE user_id = ?
ORDER BY equipped DESC, id ASC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get inventory for %q: %w", userID, err)
	}
	defer rows.Close()

	return scanInventoryRows(rows)
}

// GetEquippedItems returns all currently equipped items for userID.
func (s *Store) GetEquippedItems(ctx context.Context, userID string) ([]InventoryItem, error) {
	const query = `
SELECT id, user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json, created_at
FROM inventory_items
WHERE user_id = ? AND equipped = 1
ORDER BY id ASC`

	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get equipped items for %q: %w", userID, err)
	}
	defer rows.Close()

	return scanInventoryRows(rows)
}

// GetInventoryItem fetches a specific inventory row owned by userID.
func (s *Store) GetInventoryItem(ctx context.Context, userID string, inventoryID int64) (*InventoryItem, error) {
	const query = `
SELECT id, user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json, created_at
FROM inventory_items
WHERE id = ? AND user_id = ?`

	return scanInventoryItem(s.db.QueryRowContext(ctx, query, inventoryID, userID))
}

func getInventoryItemTx(ctx context.Context, tx *sql.Tx, userID string, inventoryID int64) (*InventoryItem, error) {
	const query = `
SELECT id, user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json, created_at
FROM inventory_items
WHERE id = ? AND user_id = ?`

	return scanInventoryItem(tx.QueryRowContext(ctx, query, inventoryID, userID))
}

// RemoveItemByID decrements qty from a specific inventory row, deleting it if quantity reaches 0.
func (s *Store) RemoveItemByID(ctx context.Context, userID string, inventoryID int64, qty int) error {
	if qty <= 0 {
		return fmt.Errorf("quantity must be positive, got %d", qty)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin remove item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentQty int
	err = tx.QueryRowContext(
		ctx,
		`SELECT quantity FROM inventory_items WHERE id = ? AND user_id = ?`,
		inventoryID, userID,
	).Scan(&currentQty)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("query inventory item %d: %w", inventoryID, err)
	}
	if currentQty < qty {
		return ErrInsufficientQuantity
	}

	if currentQty == qty {
		if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, userID); err != nil {
			return fmt.Errorf("delete inventory item %d: %w", inventoryID, err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET quantity = quantity - ? WHERE id = ? AND user_id = ?`, qty, inventoryID, userID); err != nil {
			return fmt.Errorf("decrement inventory item %d: %w", inventoryID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit remove item tx: %w", err)
	}
	return nil
}

// ConsumeItemByItemID consumes qty of an unequipped item matching itemID across one or more stacks.
func (s *Store) ConsumeItemByItemID(ctx context.Context, userID, itemID string, qty int) error {
	if qty <= 0 {
		return fmt.Errorf("quantity must be positive, got %d", qty)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin consume item tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := consumeItemTx(ctx, tx, userID, itemID, qty); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit consume item tx: %w", err)
	}
	return nil
}

// SetItemEquipped equips or unequips an inventory item atomically.
// When equipped is true, any currently equipped items with item_id in conflictItemIDs are unequipped first.
func (s *Store) SetItemEquipped(
	ctx context.Context,
	userID string,
	inventoryID int64,
	equipped bool,
	conflictItemIDs []string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin equip tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(1) FROM inventory_items WHERE id = ? AND user_id = ?`,
		inventoryID, userID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("verify item ownership: %w", err)
	}
	if exists == 0 {
		return ErrNotFound
	}

	if equipped && len(conflictItemIDs) > 0 {
		placeholders := make([]string, len(conflictItemIDs))
		args := make([]any, 0, len(conflictItemIDs)+1)
		args = append(args, userID)
		for idx, id := range conflictItemIDs {
			placeholders[idx] = "?"
			args = append(args, id)
		}
		unequipQuery := fmt.Sprintf(
			`UPDATE inventory_items SET equipped = 0 WHERE user_id = ? AND equipped = 1 AND item_id IN (%s)`,
			strings.Join(placeholders, ","),
		)
		if _, err := tx.ExecContext(ctx, unequipQuery, args...); err != nil {
			return fmt.Errorf("unequip conflicting slot items: %w", err)
		}
	}

	flag := 0
	if equipped {
		flag = 1
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE inventory_items SET equipped = ? WHERE id = ? AND user_id = ?`,
		flag, inventoryID, userID,
	); err != nil {
		return fmt.Errorf("set equipped=%v for item %d: %w", equipped, inventoryID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit equip tx: %w", err)
	}
	return nil
}

// BuyItem atomically deducts totalCost gold from the player and adds qty of itemID to inventory.
// Returns the player's updated gold balance.
func (s *Store) BuyItem(
	ctx context.Context,
	userID, itemID string,
	qty int,
	totalCost int64,
	stackable bool,
	rarity string,
) (int64, error) {
	if qty <= 0 {
		return 0, fmt.Errorf("quantity must be positive, got %d", qty)
	}
	if totalCost < 0 {
		return 0, fmt.Errorf("totalCost must not be negative, got %d", totalCost)
	}
	if rarity == "" {
		rarity = "common"
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin buy tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentGold int64
	err = tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&currentGold)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("query player gold: %w", err)
	}
	if currentGold < totalCost {
		return currentGold, ErrInsufficientGold
	}

	newGold := currentGold - totalCost
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE players SET gold = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`,
		newGold, userID,
	); err != nil {
		return 0, fmt.Errorf("deduct player gold: %w", err)
	}

	if _, err := addItemTx(ctx, tx, userID, itemID, qty, stackable, rarity, "{}"); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit buy tx: %w", err)
	}
	return newGold, nil
}

// UpgradeItemTx atomically consumes gold, upgrade material, optional protection scroll, and sets newUpgradeLevel.
func (s *Store) UpgradeItemTx(
	ctx context.Context,
	userID string,
	inventoryID int64,
	goldCost int64,
	materialItemID string,
	materialQty int,
	protectionItemID string,
	useProtection bool,
	newUpgradeLevel int,
) (remainingGold int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin upgrade tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentGold int64
	err = tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&currentGold)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("query player gold: %w", err)
	}
	if currentGold < goldCost {
		return currentGold, ErrInsufficientGold
	}

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, userID).Scan(&exists); err != nil {
		return 0, fmt.Errorf("verify upgrade target: %w", err)
	}
	if exists == 0 {
		return 0, ErrNotFound
	}

	if materialQty > 0 && materialItemID != "" {
		if err := consumeItemTx(ctx, tx, userID, materialItemID, materialQty); err != nil {
			return currentGold, err
		}
	}
	if useProtection && protectionItemID != "" {
		if err := consumeItemTx(ctx, tx, userID, protectionItemID, 1); err != nil {
			return currentGold, err
		}
	}

	remainingGold = currentGold - goldCost
	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, remainingGold, userID); err != nil {
		return 0, fmt.Errorf("deduct upgrade gold: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET upgrade_level = ? WHERE id = ? AND user_id = ?`, newUpgradeLevel, inventoryID, userID); err != nil {
		return 0, fmt.Errorf("update item upgrade level: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit upgrade tx: %w", err)
	}
	return remainingGold, nil
}

// ErrItemEquipped is returned when attempting to sell, salvage, or list an equipped item.
var ErrItemEquipped = errors.New("item is currently equipped")

// SellItemTx atomically removes qty of an unequipped inventory item and adds qty*unitPrice gold to the player.
func (s *Store) SellItemTx(
	ctx context.Context,
	userID string,
	inventoryID int64,
	qty int,
	unitPrice int64,
) (newGold int64, err error) {
	if qty <= 0 {
		return 0, fmt.Errorf("quantity must be positive, got %d", qty)
	}
	if unitPrice < 0 {
		return 0, fmt.Errorf("unitPrice must not be negative, got %d", unitPrice)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin sell tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentQty int
	var equipped int
	err = tx.QueryRowContext(
		ctx,
		`SELECT quantity, equipped FROM inventory_items WHERE id = ? AND user_id = ?`,
		inventoryID, userID,
	).Scan(&currentQty, &equipped)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("query item for sell %d: %w", inventoryID, err)
	}
	if equipped != 0 {
		return 0, ErrItemEquipped
	}
	if currentQty < qty {
		return 0, ErrInsufficientQuantity
	}

	if currentQty == qty {
		if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, userID); err != nil {
			return 0, fmt.Errorf("delete sold item %d: %w", inventoryID, err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET quantity = quantity - ? WHERE id = ? AND user_id = ?`, qty, inventoryID, userID); err != nil {
			return 0, fmt.Errorf("decrement sold item %d: %w", inventoryID, err)
		}
	}

	totalGain := unitPrice * int64(qty)
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE players SET gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`,
		totalGain, userID,
	); err != nil {
		return 0, fmt.Errorf("credit sell gold: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&newGold); err != nil {
		return 0, fmt.Errorf("read updated gold: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit sell tx: %w", err)
	}
	return newGold, nil
}

// SalvageItemTx atomically deletes an unequipped equipment item and grants reward materials.
func (s *Store) SalvageItemTx(
	ctx context.Context,
	userID string,
	inventoryID int64,
	rewards map[string]int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin salvage tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var equipped int
	err = tx.QueryRowContext(
		ctx,
		`SELECT equipped FROM inventory_items WHERE id = ? AND user_id = ?`,
		inventoryID, userID,
	).Scan(&equipped)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("query item for salvage %d: %w", inventoryID, err)
	}
	if equipped != 0 {
		return ErrItemEquipped
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, userID); err != nil {
		return fmt.Errorf("delete salvaged item %d: %w", inventoryID, err)
	}

	for matID, qty := range rewards {
		if qty <= 0 {
			continue
		}
		rarity := "common"
		if matID == "rare_essence" {
			rarity = "epic"
		} else if matID == "protection_scroll" {
			rarity = "rare"
		}
		if _, err := addItemTx(ctx, tx, userID, matID, qty, true, rarity, "{}"); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// CraftItemTx atomically consumes gold and required materials and grants the crafted item.
func (s *Store) CraftItemTx(
	ctx context.Context,
	userID string,
	goldCost int64,
	ingredients map[string]int,
	resultItemID string,
	resultQty int,
	stackable bool,
	rarity string,
	metadataJSON string,
) (*InventoryItem, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("begin craft tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var gold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&gold); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	if gold < goldCost {
		return nil, gold, ErrInsufficientGold
	}

	for itemID, qty := range ingredients {
		if qty <= 0 {
			continue
		}
		if err := consumeItemTx(ctx, tx, userID, itemID, qty); err != nil {
			return nil, gold, err
		}
	}

	newGold := gold - goldCost
	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, newGold, userID); err != nil {
		return nil, 0, err
	}

	item, err := addItemTx(ctx, tx, userID, resultItemID, resultQty, stackable, rarity, metadataJSON)
	if err != nil {
		return nil, 0, err
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return item, newGold, nil
}

// ReforgeItemTx atomically consumes gold and material, then replaces metadata_json on the target item.
func (s *Store) ReforgeItemTx(
	ctx context.Context,
	userID string,
	inventoryID int64,
	goldCost int64,
	materialID string,
	materialQty int,
	newMetadataJSON string,
) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin reforge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var gold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, userID).Scan(&gold); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	if gold < goldCost {
		return gold, ErrInsufficientGold
	}

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, userID).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, ErrNotFound
	}

	if materialID != "" && materialQty > 0 {
		if err := consumeItemTx(ctx, tx, userID, materialID, materialQty); err != nil {
			return gold, err
		}
	}

	newGold := gold - goldCost
	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, newGold, userID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET metadata_json = ? WHERE id = ? AND user_id = ?`, newMetadataJSON, inventoryID, userID); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newGold, nil
}

func consumeItemTx(ctx context.Context, tx *sql.Tx, userID, itemID string, qty int) error {
	var total sql.NullInt64
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(quantity), 0) FROM inventory_items WHERE user_id = ? AND item_id = ? AND equipped = 0`,
		userID, itemID,
	).Scan(&total); err != nil {
		return fmt.Errorf("sum item %q in tx: %w", itemID, err)
	}
	if int(total.Int64) < qty {
		return ErrInsufficientQuantity
	}

	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, quantity FROM inventory_items WHERE user_id = ? AND item_id = ? AND equipped = 0 ORDER BY id ASC`,
		userID, itemID,
	)
	if err != nil {
		return fmt.Errorf("list item %q stacks in tx: %w", itemID, err)
	}
	type stackRow struct {
		id  int64
		qty int
	}
	var stacks []stackRow
	for rows.Next() {
		var sr stackRow
		if err := rows.Scan(&sr.id, &sr.qty); err != nil {
			rows.Close()
			return fmt.Errorf("scan item %q stack: %w", itemID, err)
		}
		stacks = append(stacks, sr)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate item %q stacks: %w", itemID, err)
	}
	rows.Close()

	remaining := qty
	for _, sr := range stacks {
		if remaining <= 0 {
			break
		}
		if sr.qty <= remaining {
			if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ?`, sr.id); err != nil {
				return fmt.Errorf("delete item %d in tx: %w", sr.id, err)
			}
			remaining -= sr.qty
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE inventory_items SET quantity = quantity - ? WHERE id = ?`, remaining, sr.id); err != nil {
				return fmt.Errorf("decrement item %d in tx: %w", sr.id, err)
			}
			remaining = 0
		}
	}
	if remaining > 0 {
		return ErrInsufficientQuantity
	}
	return nil
}

// CountItemQuantity returns the total unequipped quantity of itemID owned by userID.
func (s *Store) CountItemQuantity(ctx context.Context, userID, itemID string) (int, error) {
	var total sql.NullInt64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(quantity), 0) FROM inventory_items WHERE user_id = ? AND item_id = ? AND equipped = 0`,
		userID, itemID,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count item %q: %w", itemID, err)
	}
	return int(total.Int64), nil
}

func scanInventoryItem(row *sql.Row) (*InventoryItem, error) {
	var item InventoryItem
	var equippedInt int
	err := row.Scan(
		&item.ID, &item.UserID, &item.ItemID, &item.Quantity,
		&equippedInt, &item.UpgradeLevel, &item.Rarity, &item.MetadataJSON, &item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan inventory item: %w", err)
	}
	item.Equipped = equippedInt != 0
	return &item, nil
}

func scanInventoryRows(rows *sql.Rows) ([]InventoryItem, error) {
	var items []InventoryItem
	for rows.Next() {
		var item InventoryItem
		var equippedInt int
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.ItemID, &item.Quantity,
			&equippedInt, &item.UpgradeLevel, &item.Rarity, &item.MetadataJSON, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan inventory row: %w", err)
		}
		item.Equipped = equippedInt != 0
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate inventory rows: %w", err)
	}
	return items, nil
}
