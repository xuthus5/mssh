package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/xuthus5/mssh/internal/model"
)

func CreateMacroGroup(db *sql.DB, group model.MacroGroup) (*model.MacroGroup, error) {
	result, err := db.Exec("INSERT INTO macro_groups (name, sort_order) VALUES (?, ?)", group.Name, group.SortOrder)
	if err != nil {
		return nil, fmt.Errorf("create macro group: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("create macro group: last insert id: %w", err)
	}
	now := time.Now()
	group.ID = id
	group.IsDefault = false
	group.CreatedAt = now
	group.UpdatedAt = now
	return &group, nil
}

func ListMacroGroups(db *sql.DB) ([]model.MacroGroup, error) {
	rows, err := db.Query(`SELECT id, name, is_default, sort_order, created_at, updated_at
		FROM macro_groups ORDER BY is_default DESC, sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list macro groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	groups := make([]model.MacroGroup, 0)
	for rows.Next() {
		var group model.MacroGroup
		var createdAt, updatedAt string
		if err := rows.Scan(&group.ID, &group.Name, &group.IsDefault, &group.SortOrder, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan macro group: %w", err)
		}
		if group.CreatedAt, err = time.Parse("2006-01-02 15:04:05", createdAt); err != nil {
			return nil, fmt.Errorf("scan macro group: parse created_at: %w", err)
		}
		if group.UpdatedAt, err = time.Parse("2006-01-02 15:04:05", updatedAt); err != nil {
			return nil, fmt.Errorf("scan macro group: parse updated_at: %w", err)
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func UpdateMacroGroup(db *sql.DB, group model.MacroGroup) error {
	result, err := db.Exec("UPDATE macro_groups SET name = ?, sort_order = ?, updated_at = datetime('now') WHERE id = ? AND is_default = 0", group.Name, group.SortOrder, group.ID)
	if err != nil {
		return fmt.Errorf("update macro group: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update macro group: rows affected: %w", err)
	}
	if changed == 0 {
		return fmt.Errorf("update macro group: group not found or protected")
	}
	return nil
}

func DeleteMacroGroup(db *sql.DB, id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("delete macro group: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := moveMacrosFromGroup(tx, id); err != nil {
		return err
	}
	result, err := tx.Exec("DELETE FROM macro_groups WHERE id = ? AND is_default = 0", id)
	if err != nil {
		return fmt.Errorf("delete macro group: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete macro group: rows affected: %w", err)
	}
	if changed == 0 {
		return fmt.Errorf("delete macro group: group not found or protected")
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("delete macro group: commit: %w", err)
	}
	return nil
}

func moveMacrosFromGroup(tx *sql.Tx, groupID int64) error {
	var isDefault bool
	if err := tx.QueryRow("SELECT is_default FROM macro_groups WHERE id = ?", groupID).Scan(&isDefault); err != nil {
		return fmt.Errorf("delete macro group: find group: %w", err)
	}
	if isDefault {
		return fmt.Errorf("delete macro group: default group cannot be deleted")
	}
	var defaultID int64
	if err := tx.QueryRow("SELECT id FROM macro_groups WHERE is_default = 1 ORDER BY id LIMIT 1").Scan(&defaultID); err != nil {
		return fmt.Errorf("delete macro group: find default group: %w", err)
	}
	if _, err := tx.Exec("UPDATE macros SET group_id = ? WHERE group_id = ?", defaultID, groupID); err != nil {
		return fmt.Errorf("delete macro group: move macros: %w", err)
	}
	return nil
}
