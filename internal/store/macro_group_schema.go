package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/xuthus5/mssh/internal/model"
)

func initializeMacroGroupSchema(tx *sql.Tx) error {
	defaultID, err := ensureDefaultMacroGroup(tx)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE macro_groups SET is_default = CASE WHEN id = ? THEN 1 ELSE 0 END", defaultID); err != nil {
		return fmt.Errorf("select default macro group: %w", err)
	}
	return assignLegacyMacros(tx, defaultID)
}

func ensureDefaultMacroGroup(tx *sql.Tx) (int64, error) {
	var defaultID int64
	err := tx.QueryRow("SELECT id FROM macro_groups WHERE is_default = 1 ORDER BY id LIMIT 1").Scan(&defaultID)
	if err == nil {
		return defaultID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("find default macro group: %w", err)
	}
	return createDefaultMacroGroup(tx)
}

func createDefaultMacroGroup(tx *sql.Tx) (int64, error) {
	result, err := tx.Exec("INSERT INTO macro_groups (name, is_default) VALUES (?, 1)", model.DefaultMacroGroupName)
	if err == nil {
		id, idErr := result.LastInsertId()
		if idErr != nil {
			return 0, fmt.Errorf("read default macro group id: %w", idErr)
		}
		return id, nil
	}
	if !strings.Contains(err.Error(), "UNIQUE") {
		return 0, fmt.Errorf("create default macro group: %w", err)
	}
	return markNamedDefaultMacroGroup(tx)
}

func markNamedDefaultMacroGroup(tx *sql.Tx) (int64, error) {
	var defaultID int64
	if err := tx.QueryRow("SELECT id FROM macro_groups WHERE name = ?", model.DefaultMacroGroupName).Scan(&defaultID); err != nil {
		return 0, fmt.Errorf("find named default macro group: %w", err)
	}
	if _, err := tx.Exec("UPDATE macro_groups SET is_default = 1 WHERE id = ?", defaultID); err != nil {
		return 0, fmt.Errorf("mark default macro group: %w", err)
	}
	return defaultID, nil
}

func assignLegacyMacros(tx *sql.Tx, defaultID int64) error {
	columns, err := tableColumnNames(tx, "macros")
	if err != nil {
		return err
	}
	if _, exists := columns["group_id"]; !exists {
		if _, err = tx.Exec("ALTER TABLE macros ADD COLUMN group_id INTEGER REFERENCES macro_groups(id) ON DELETE RESTRICT"); err != nil {
			return fmt.Errorf("add macro group_id: %w", err)
		}
	}
	if _, exists := columns["file_path"]; !exists {
		if _, err = tx.Exec("ALTER TABLE macros ADD COLUMN file_path TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("add macro file_path: %w", err)
		}
	}
	if _, err = tx.Exec("UPDATE macros SET group_id = ? WHERE group_id IS NULL OR group_id NOT IN (SELECT id FROM macro_groups)", defaultID); err != nil {
		return fmt.Errorf("assign default macro group: %w", err)
	}
	return nil
}

func tableColumnNames(tx *sql.Tx, table string) (map[string]struct{}, error) {
	if table != "macros" {
		return nil, fmt.Errorf("unsupported schema table %q", table)
	}
	rows, err := tx.Query("SELECT name FROM pragma_table_info('macros')")
	if err != nil {
		return nil, fmt.Errorf("inspect macro columns: %w", err)
	}
	defer func() { _ = rows.Close() }()
	columns := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan macro column: %w", err)
		}
		columns[name] = struct{}{}
	}
	return columns, rows.Err()
}
