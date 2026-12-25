package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// MarketTaxRate is the default 5% marketplace fee deducted from the seller's proceeds.
const MarketTaxRate = 0.05

var (
	// ErrListingNotActive is returned when a listing is already sold, cancelled, or expired.
	ErrListingNotActive = errors.New("market listing is no longer active")
	// ErrCannotBuyOwnListing is returned when a player attempts to buy their own listing.
	ErrCannotBuyOwnListing = errors.New("cannot buy your own listing")
)

// MarketListing represents a row in the market_listings table.
type MarketListing struct {
	ID           int64
	SellerID     string
	SellerName   string
	ItemID       string
	Quantity     int
	UpgradeLevel int
	Rarity       string
	MetadataJSON string
	Price        int64
	Status       string
	BuyerID      string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

// ListMarketItemTx atomically moves an unequipped inventory item into an active market listing.
func (s *Store) ListMarketItemTx(
	ctx context.Context,
	sellerID string,
	inventoryID int64,
	price int64,
	ttl time.Duration,
) (*MarketListing, error) {
	if price <= 0 {
		return nil, errors.New("listing price must be positive")
	}
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin market list tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var itemID, rarity, metaJSON string
	var qty, upgradeLevel, equipped int
	err = tx.QueryRowContext(
		ctx,
		`SELECT item_id, quantity, upgrade_level, rarity, metadata_json, equipped FROM inventory_items WHERE id = ? AND user_id = ?`,
		inventoryID, sellerID,
	).Scan(&itemID, &qty, &upgradeLevel, &rarity, &metaJSON, &equipped)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query item to list: %w", err)
	}
	if equipped != 0 {
		return nil, ErrItemEquipped
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM inventory_items WHERE id = ? AND user_id = ?`, inventoryID, sellerID); err != nil {
		return nil, fmt.Errorf("remove listed item from inventory: %w", err)
	}

	expiresAt := time.Now().UTC().Add(ttl)
	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO market_listings (seller_id, item_id, quantity, upgrade_level, rarity, metadata_json, price, status, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)`,
		sellerID, itemID, qty, upgradeLevel, rarity, metaJSON, price, expiresAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert market listing: %w", err)
	}
	listingID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMarketListing(ctx, listingID)
}

// GetMarketListing returns a single listing joined with seller name.
func (s *Store) GetMarketListing(ctx context.Context, listingID int64) (*MarketListing, error) {
	const q = `
SELECT m.id, m.seller_id, COALESCE(p.name, m.seller_id), m.item_id, m.quantity, m.upgrade_level,
       m.rarity, m.metadata_json, m.price, m.status, m.buyer_id, m.created_at, m.expires_at
FROM market_listings m
LEFT JOIN players p ON p.user_id = m.seller_id
WHERE m.id = ?`
	var ml MarketListing
	err := s.db.QueryRowContext(ctx, q, listingID).Scan(
		&ml.ID, &ml.SellerID, &ml.SellerName, &ml.ItemID, &ml.Quantity, &ml.UpgradeLevel,
		&ml.Rarity, &ml.MetadataJSON, &ml.Price, &ml.Status, &ml.BuyerID, &ml.CreatedAt, &ml.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ml, nil
}

// ListActiveMarketListings returns currently active non-expired listings paginated.
func (s *Store) ListActiveMarketListings(ctx context.Context, offset, limit int) ([]MarketListing, error) {
	if limit <= 0 {
		limit = 8
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
SELECT m.id, m.seller_id, COALESCE(p.name, m.seller_id), m.item_id, m.quantity, m.upgrade_level,
       m.rarity, m.metadata_json, m.price, m.status, m.buyer_id, m.created_at, m.expires_at
FROM market_listings m
LEFT JOIN players p ON p.user_id = m.seller_id
WHERE m.status = 'active' AND m.expires_at > CURRENT_TIMESTAMP
ORDER BY m.created_at DESC, m.id DESC
LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMarketRows(rows)
}

// ListSellerMarketListings returns active listings belonging to sellerID.
func (s *Store) ListSellerMarketListings(ctx context.Context, sellerID string) ([]MarketListing, error) {
	const q = `
SELECT m.id, m.seller_id, COALESCE(p.name, m.seller_id), m.item_id, m.quantity, m.upgrade_level,
       m.rarity, m.metadata_json, m.price, m.status, m.buyer_id, m.created_at, m.expires_at
FROM market_listings m
LEFT JOIN players p ON p.user_id = m.seller_id
WHERE m.seller_id = ? AND m.status = 'active'
ORDER BY m.created_at DESC, m.id DESC`
	rows, err := s.db.QueryContext(ctx, q, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMarketRows(rows)
}

// BuyMarketListingTx atomically purchases an active listing, preserving upgrade/rarity/metadata and deducting seller tax.
func (s *Store) BuyMarketListingTx(
	ctx context.Context,
	buyerID string,
	listingID int64,
	taxRate float64,
) (listing *MarketListing, taxPaid int64, sellerProceeds int64, err error) {
	if taxRate < 0 || taxRate >= 1 {
		taxRate = MarketTaxRate
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("begin buy listing tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var ml MarketListing
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, seller_id, item_id, quantity, upgrade_level, rarity, metadata_json, price, status, expires_at
		 FROM market_listings WHERE id = ?`,
		listingID,
	).Scan(&ml.ID, &ml.SellerID, &ml.ItemID, &ml.Quantity, &ml.UpgradeLevel, &ml.Rarity, &ml.MetadataJSON, &ml.Price, &ml.Status, &ml.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, 0, err
	}
	if ml.Status != "active" || time.Now().UTC().After(ml.ExpiresAt) {
		return nil, 0, 0, ErrListingNotActive
	}
	if ml.SellerID == buyerID {
		return nil, 0, 0, ErrCannotBuyOwnListing
	}

	var buyerGold int64
	if err := tx.QueryRowContext(ctx, `SELECT gold FROM players WHERE user_id = ?`, buyerID).Scan(&buyerGold); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, 0, 0, ErrNotFound
		}
		return nil, 0, 0, err
	}
	if buyerGold < ml.Price {
		return nil, 0, 0, ErrInsufficientGold
	}

	// Mark sold atomically first
	res, err := tx.ExecContext(
		ctx,
		`UPDATE market_listings SET status = 'sold', buyer_id = ? WHERE id = ? AND status = 'active'`,
		buyerID, listingID,
	)
	if err != nil {
		return nil, 0, 0, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, 0, 0, ErrListingNotActive
	}

	taxPaid = int64(float64(ml.Price) * taxRate)
	sellerProceeds = ml.Price - taxPaid

	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold - ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, ml.Price, buyerID); err != nil {
		return nil, 0, 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET gold = gold + ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?`, sellerProceeds, ml.SellerID); err != nil {
		return nil, 0, 0, err
	}

	// Insert exact item copy preserving upgrade_level, rarity, metadata_json
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO inventory_items (user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json)
		 VALUES (?, ?, ?, 0, ?, ?, ?)`,
		buyerID, ml.ItemID, ml.Quantity, ml.UpgradeLevel, ml.Rarity, ml.MetadataJSON,
	); err != nil {
		return nil, 0, 0, fmt.Errorf("deliver market item: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, 0, err
	}
	ml.Status = "sold"
	ml.BuyerID = buyerID
	return &ml, taxPaid, sellerProceeds, nil
}

// CancelMarketListingTx cancels an active listing owned by sellerID and returns the exact item to their inventory.
func (s *Store) CancelMarketListingTx(ctx context.Context, sellerID string, listingID int64) (*MarketListing, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var ml MarketListing
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, seller_id, item_id, quantity, upgrade_level, rarity, metadata_json, price, status
		 FROM market_listings WHERE id = ?`,
		listingID,
	).Scan(&ml.ID, &ml.SellerID, &ml.ItemID, &ml.Quantity, &ml.UpgradeLevel, &ml.Rarity, &ml.MetadataJSON, &ml.Price, &ml.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ml.SellerID != sellerID {
		return nil, ErrNotFound
	}
	if ml.Status != "active" {
		return nil, ErrListingNotActive
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE market_listings SET status = 'cancelled' WHERE id = ? AND status = 'active'`,
		listingID,
	)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, ErrListingNotActive
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO inventory_items (user_id, item_id, quantity, equipped, upgrade_level, rarity, metadata_json)
		 VALUES (?, ?, ?, 0, ?, ?, ?)`,
		sellerID, ml.ItemID, ml.Quantity, ml.UpgradeLevel, ml.Rarity, ml.MetadataJSON,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	ml.Status = "cancelled"
	return &ml, nil
}

func scanMarketRows(rows *sql.Rows) ([]MarketListing, error) {
	var out []MarketListing
	for rows.Next() {
		var ml MarketListing
		if err := rows.Scan(
			&ml.ID, &ml.SellerID, &ml.SellerName, &ml.ItemID, &ml.Quantity, &ml.UpgradeLevel,
			&ml.Rarity, &ml.MetadataJSON, &ml.Price, &ml.Status, &ml.BuyerID, &ml.CreatedAt, &ml.ExpiresAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ml)
	}
	return out, rows.Err()
}
