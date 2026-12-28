package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (db *DB) GetShoppingLists() ([]ShoppingList, error) {
	rows, err := db.conn.Query(`
		SELECT sl.id, sl.name, sl.category_id, sl.created_at, sl.updated_at,
			c.id, c.name, c.color, c.icon,
			COUNT(si.id) AS item_count,
			COUNT(CASE WHEN si.purchased = 1 THEN 1 END) AS done_count
		FROM shopping_lists sl
		LEFT JOIN categories c ON sl.category_id = c.id
		LEFT JOIN shopping_items si ON si.list_id = sl.id
		GROUP BY sl.id
		ORDER BY sl.updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query shopping lists: %w", err)
	}
	defer rows.Close()

	var lists []ShoppingList
	for rows.Next() {
		var l ShoppingList
		var catIDInt sql.NullInt64
		var catName, catColor, catIcon sql.NullString
		if err := rows.Scan(&l.ID, &l.Name, &l.CategoryID, &l.CreatedAt, &l.UpdatedAt,
			&catIDInt, &catName, &catColor, &catIcon,
			&l.ItemCount, &l.DoneCount); err != nil {
			return nil, fmt.Errorf("scan shopping list: %w", err)
		}
		if catIDInt.Valid {
			l.Category = &Category{ID: catIDInt.Int64, Name: catName.String, Color: catColor.String, Icon: catIcon.String}
		}
		lists = append(lists, l)
	}
	return lists, rows.Err()
}

func (db *DB) GetShoppingList(id int64) (*ShoppingList, error) {
	var l ShoppingList
	var catIDInt sql.NullInt64
	var catName, catColor, catIcon sql.NullString
	err := db.conn.QueryRow(`
		SELECT sl.id, sl.name, sl.category_id, sl.created_at, sl.updated_at,
			c.id, c.name, c.color, c.icon,
			COUNT(si.id) AS item_count,
			COUNT(CASE WHEN si.purchased = 1 THEN 1 END) AS done_count
		FROM shopping_lists sl
		LEFT JOIN categories c ON sl.category_id = c.id
		LEFT JOIN shopping_items si ON si.list_id = sl.id
		WHERE sl.id = ?
		GROUP BY sl.id`, id).
		Scan(&l.ID, &l.Name, &l.CategoryID, &l.CreatedAt, &l.UpdatedAt,
			&catIDInt, &catName, &catColor, &catIcon,
			&l.ItemCount, &l.DoneCount)
	if err != nil {
		return nil, fmt.Errorf("get shopping list %d: %w", id, err)
	}
	if catIDInt.Valid {
		l.Category = &Category{ID: catIDInt.Int64, Name: catName.String, Color: catColor.String, Icon: catIcon.String}
	}
	return &l, nil
}

func (db *DB) CreateShoppingList(l *ShoppingList) error {
	now := time.Now()
	res, err := db.conn.Exec("INSERT INTO shopping_lists (name, category_id, created_at, updated_at) VALUES (?, ?, ?, ?)",
		l.Name, l.CategoryID, now, now)
	if err != nil {
		return fmt.Errorf("insert shopping list: %w", err)
	}
	l.ID, _ = res.LastInsertId()
	l.CreatedAt = now
	l.UpdatedAt = now
	return nil
}

func (db *DB) UpdateShoppingList(l *ShoppingList) error {
	now := time.Now()
	_, err := db.conn.Exec("UPDATE shopping_lists SET name = ?, category_id = ?, updated_at = ? WHERE id = ?",
		l.Name, l.CategoryID, now, l.ID)
	if err != nil {
		return fmt.Errorf("update shopping list: %w", err)
	}
	l.UpdatedAt = now
	return nil
}

func (db *DB) DeleteShoppingList(id int64) error {
	_, err := db.conn.Exec("DELETE FROM shopping_lists WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete shopping list: %w", err)
	}
	return nil
}

func (db *DB) GetShoppingItems(listID int64, sort string) ([]ShoppingItem, error) {
	orderClause := "si.purchased ASC, LOWER(si.name) ASC"
	switch sort {
	case "manual":
		orderClause = "si.purchased ASC, si.sort_order ASC, si.created_at DESC"
	case "category":
		orderClause = "si.purchased ASC, c.name IS NULL ASC, LOWER(c.name) ASC, LOWER(si.name) ASC"
	}
	rows, err := db.conn.Query(`
		SELECT si.id, si.list_id, si.name, si.quantity, si.unit, si.purchased,
			si.category_id, si.sort_order, si.created_at, si.updated_at,
			c.id, c.name, c.color, c.icon
		FROM shopping_items si
		LEFT JOIN categories c ON si.category_id = c.id
		WHERE si.list_id = ?
		ORDER BY `+orderClause, listID)
	if err != nil {
		return nil, fmt.Errorf("query shopping items: %w", err)
	}
	defer rows.Close()

	var items []ShoppingItem
	for rows.Next() {
		var item ShoppingItem
		var catIDInt sql.NullInt64
		var catName, catColor, catIcon sql.NullString
		if err := rows.Scan(&item.ID, &item.ListID, &item.Name, &item.Quantity, &item.Unit,
			&item.Purchased, &item.CategoryID, &item.SortOrder, &item.CreatedAt, &item.UpdatedAt,
			&catIDInt, &catName, &catColor, &catIcon); err != nil {
			return nil, fmt.Errorf("scan shopping item: %w", err)
		}
		if catIDInt.Valid {
			item.Category = &Category{ID: catIDInt.Int64, Name: catName.String, Color: catColor.String, Icon: catIcon.String}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range items {
		tags, err := db.getShoppingItemTags(items[i].ID)
		if err != nil {
			return nil, err
		}
		items[i].Tags = tags
	}

	return items, nil
}

func (db *DB) getShoppingItemTags(itemID int64) ([]Tag, error) {
	rows, err := db.conn.Query(`
		SELECT t.id, t.name, t.color
		FROM tags t
		JOIN shopping_item_tags sit ON t.id = sit.tag_id
		WHERE sit.shopping_item_id = ?
		ORDER BY t.name`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query shopping item tags: %w", err)
	}
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

func (db *DB) GetShoppingItem(id int64) (*ShoppingItem, error) {
	var item ShoppingItem
	var catIDInt sql.NullInt64
	var catName, catColor, catIcon sql.NullString
	err := db.conn.QueryRow(`
		SELECT si.id, si.list_id, si.name, si.quantity, si.unit, si.purchased,
			si.category_id, si.sort_order, si.created_at, si.updated_at,
			c.id, c.name, c.color, c.icon
		FROM shopping_items si
		LEFT JOIN categories c ON si.category_id = c.id
		WHERE si.id = ?`, id).
		Scan(&item.ID, &item.ListID, &item.Name, &item.Quantity, &item.Unit,
			&item.Purchased, &item.CategoryID, &item.SortOrder, &item.CreatedAt, &item.UpdatedAt,
			&catIDInt, &catName, &catColor, &catIcon)
	if err != nil {
		return nil, fmt.Errorf("get shopping item %d: %w", id, err)
	}
	if catIDInt.Valid {
		item.Category = &Category{ID: catIDInt.Int64, Name: catName.String, Color: catColor.String, Icon: catIcon.String}
	}
	tags, err := db.getShoppingItemTags(item.ID)
	if err != nil {
		return nil, err
	}
	item.Tags = tags
	return &item, nil
}

// FindShoppingItemByName looks up an item on the list by case-insensitive
// name. It returns nil, nil when there is no match, so callers can tell "not
// on the list" apart from a database failure.
func (db *DB) FindShoppingItemByName(listID int64, name string) (*ShoppingItem, error) {
	var item ShoppingItem
	var catIDInt sql.NullInt64
	var catName, catColor, catIcon sql.NullString
	err := db.conn.QueryRow(`
		SELECT si.id, si.list_id, si.name, si.quantity, si.unit, si.purchased,
			si.category_id, si.sort_order, si.created_at, si.updated_at,
			c.id, c.name, c.color, c.icon
		FROM shopping_items si
		LEFT JOIN categories c ON si.category_id = c.id
		WHERE si.list_id = ? AND unicode_lower(si.name) = unicode_lower(?)`, listID, name).
		Scan(&item.ID, &item.ListID, &item.Name, &item.Quantity, &item.Unit,
			&item.Purchased, &item.CategoryID, &item.SortOrder, &item.CreatedAt, &item.UpdatedAt,
			&catIDInt, &catName, &catColor, &catIcon)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find shopping item: %w", err)
	}
	if catIDInt.Valid {
		item.Category = &Category{ID: catIDInt.Int64, Name: catName.String, Color: catColor.String, Icon: catIcon.String}
	}
	return &item, nil
}

// ReactivateShoppingItem un-purchases an item that is already on the list. It
// changes only what was given: a quantity below 1, a blank unit, a nil category
// and nil tags keep the stored value, so re-adding an item by typing just its
// name does not wipe it. An item that was bought starts again from quantity 1.
func (db *DB) ReactivateShoppingItem(id int64, quantity int, unit string, categoryID *int64, tagIDs []int64) error {
	item, err := db.GetShoppingItem(id)
	if err != nil {
		return fmt.Errorf("reactivate shopping item %d: %w", id, err)
	}
	if quantity >= 1 {
		item.Quantity = quantity
	} else if item.Purchased {
		item.Quantity = 1
	}
	if unit != "" {
		item.Unit = unit
	}
	if categoryID != nil {
		item.CategoryID = categoryID
	}
	item.Purchased = false

	err = db.inTx(func(tx *sql.Tx) error {
		if err := updateShoppingItem(tx, item); err != nil {
			return err
		}
		if tagIDs == nil {
			return nil
		}
		return setShoppingItemTags(tx, item.ID, tagIDs)
	})
	if err != nil {
		return err
	}
	db.recordShoppingHistory(item.Name, item.Unit, item.Quantity, item.CategoryID)
	return nil
}

// CreateShoppingItemWithTags inserts the item and its tags in one transaction,
// so a failed tag write cannot leave an untagged item behind. History is
// best-effort and recorded only after the commit, outside the transaction.
func (db *DB) CreateShoppingItemWithTags(item *ShoppingItem, tagIDs []int64) error {
	err := db.inTx(func(tx *sql.Tx) error {
		if err := createShoppingItem(tx, item); err != nil {
			return err
		}
		return setShoppingItemTags(tx, item.ID, tagIDs)
	})
	if err != nil {
		return err
	}
	db.recordShoppingHistory(item.Name, item.Unit, item.Quantity, item.CategoryID)
	return nil
}

func createShoppingItem(q querier, item *ShoppingItem) error {
	if item.CategoryID == nil {
		// Best-effort: use the category this item had last time, if any.
		q.QueryRow("SELECT category_id FROM shopping_history WHERE unicode_lower(name) = unicode_lower(?)", item.Name).Scan(&item.CategoryID)
	}

	now := time.Now()
	var maxOrder int
	q.QueryRow("SELECT COALESCE(MAX(sort_order), 0) FROM shopping_items WHERE list_id = ?", item.ListID).Scan(&maxOrder)

	res, err := q.Exec(`
		INSERT INTO shopping_items (list_id, name, quantity, unit, purchased, category_id, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ListID, item.Name, item.Quantity, item.Unit, item.Purchased,
		item.CategoryID, maxOrder+1, now, now)
	if err != nil {
		return fmt.Errorf("insert shopping item: %w", err)
	}
	item.ID, _ = res.LastInsertId()
	item.SortOrder = maxOrder + 1
	item.CreatedAt = now
	item.UpdatedAt = now

	q.Exec("UPDATE shopping_lists SET updated_at = ? WHERE id = ?", now, item.ListID)
	return nil
}

func (db *DB) UpdateShoppingItem(item *ShoppingItem) error {
	return updateShoppingItem(db.conn, item)
}

// UpdateShoppingItemWithTags saves the item and replaces its tags in one
// transaction, so either both changes land or neither does.
func (db *DB) UpdateShoppingItemWithTags(item *ShoppingItem, tagIDs []int64) error {
	return db.inTx(func(tx *sql.Tx) error {
		if err := updateShoppingItem(tx, item); err != nil {
			return err
		}
		return setShoppingItemTags(tx, item.ID, tagIDs)
	})
}

func updateShoppingItem(q querier, item *ShoppingItem) error {
	now := time.Now()
	_, err := q.Exec(`
		UPDATE shopping_items SET name = ?, quantity = ?, unit = ?, purchased = ?,
			category_id = ?, sort_order = ?, updated_at = ?
		WHERE id = ?`,
		item.Name, item.Quantity, item.Unit, item.Purchased,
		item.CategoryID, item.SortOrder, now, item.ID)
	if err != nil {
		return fmt.Errorf("update shopping item: %w", err)
	}
	item.UpdatedAt = now

	q.Exec("UPDATE shopping_lists SET updated_at = ? WHERE id = ?", now, item.ListID)
	return nil
}

// SetShoppingItemPurchased ticks or unticks an item and counts as activity on
// the list. It sets the state asked for rather than flipping the stored one, so
// a tick from an out-of-date page cannot undo someone else's.
func (db *DB) SetShoppingItemPurchased(id int64, purchased bool) error {
	now := time.Now()
	if _, err := db.conn.Exec(`
		UPDATE shopping_items SET purchased = ?, updated_at = ? WHERE id = ?`, purchased, now, id); err != nil {
		return fmt.Errorf("set shopping item purchased: %w", err)
	}

	db.conn.Exec(`UPDATE shopping_lists SET updated_at = ?
		WHERE id = (SELECT list_id FROM shopping_items WHERE id = ?)`, now, id)
	return nil
}

func (db *DB) DeleteShoppingItem(id int64) error {
	_, err := db.conn.Exec("DELETE FROM shopping_items WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete shopping item: %w", err)
	}
	return nil
}

func (db *DB) SetShoppingItemTags(itemID int64, tagIDs []int64) error {
	return db.inTx(func(tx *sql.Tx) error {
		return setShoppingItemTags(tx, itemID, tagIDs)
	})
}

func setShoppingItemTags(q querier, itemID int64, tagIDs []int64) error {
	if _, err := q.Exec("DELETE FROM shopping_item_tags WHERE shopping_item_id = ?", itemID); err != nil {
		return fmt.Errorf("clear shopping item tags: %w", err)
	}

	if len(tagIDs) > 0 {
		placeholders := make([]string, len(tagIDs))
		args := make([]interface{}, 0, len(tagIDs)*2)
		for i, tid := range tagIDs {
			placeholders[i] = "(?, ?)"
			args = append(args, itemID, tid)
		}
		query := "INSERT OR IGNORE INTO shopping_item_tags (shopping_item_id, tag_id) VALUES " + strings.Join(placeholders, ", ")
		if _, err := q.Exec(query, args...); err != nil {
			return fmt.Errorf("insert shopping item tags: %w", err)
		}
	}
	return nil
}

// recordShoppingHistory remembers what was last used for an item. A blank unit
// or missing category keeps the remembered one.
func (db *DB) recordShoppingHistory(name, unit string, quantity int, categoryID *int64) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	var existingID int64
	err := db.conn.QueryRow("SELECT id FROM shopping_history WHERE unicode_lower(name) = ?", normalized).Scan(&existingID)
	if err == nil {
		db.conn.Exec(`UPDATE shopping_history SET use_count = use_count + 1, last_used = CURRENT_TIMESTAMP,
			default_quantity = ?, unit = COALESCE(NULLIF(?, ''), unit), category_id = COALESCE(?, category_id) WHERE id = ?`,
			quantity, unit, categoryID, existingID)
	} else {
		db.conn.Exec(`INSERT INTO shopping_history (name, unit, default_quantity, category_id, use_count, last_used)
			VALUES (?, ?, ?, ?, 1, CURRENT_TIMESTAMP)`,
			name, unit, quantity, categoryID)
	}
}

func (db *DB) SearchShoppingHistory(query string) ([]ShoppingHistory, error) {
	rows, err := db.conn.Query(`
		SELECT id, name, unit, default_quantity, category_id, use_count, last_used
		FROM shopping_history
		WHERE unicode_lower(name) LIKE ?
		ORDER BY use_count DESC, last_used DESC
		LIMIT 20`, "%"+strings.ToLower(query)+"%")
	if err != nil {
		return nil, fmt.Errorf("search shopping history: %w", err)
	}
	defer rows.Close()

	var results []ShoppingHistory
	for rows.Next() {
		var h ShoppingHistory
		if err := rows.Scan(&h.ID, &h.Name, &h.Unit, &h.DefaultQuantity, &h.CategoryID, &h.UseCount, &h.LastUsed); err != nil {
			return nil, fmt.Errorf("scan shopping history: %w", err)
		}
		results = append(results, h)
	}
	return results, rows.Err()
}

func (db *DB) ReorderShoppingItems(listID int64, itemIDs []int64) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	for i, id := range itemIDs {
		if _, err := tx.Exec("UPDATE shopping_items SET sort_order = ? WHERE id = ? AND list_id = ?", i, id, listID); err != nil {
			return fmt.Errorf("reorder shopping item: %w", err)
		}
	}

	return tx.Commit()
}
