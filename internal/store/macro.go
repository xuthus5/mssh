package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/xuthus5/mssh/internal/model"
)

func CreateMacro(db *sql.DB, m model.Macro) (*model.Macro, error) {
	groupID, err := resolveMacroGroupID(db, m.GroupID)
	if err != nil {
		return nil, fmt.Errorf("create macro: %w", err)
	}
	result, err := db.Exec(
		"INSERT INTO macros (name, command, file_path, shortcut, delay_ms, group_id, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?)",
		m.Name, m.Command, m.FilePath, m.Shortcut, m.DelayMs, groupID, m.SortOrder,
	)
	if err != nil {
		return nil, fmt.Errorf("create macro: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("create macro: last insert id: %w", err)
	}
	m.ID = id
	m.GroupID = groupID
	m.CreatedAt = time.Now()
	return &m, nil
}

//nolint:dupl // CRUD pattern
func ListMacros(db *sql.DB) ([]model.Macro, error) {
	rows, err := db.Query("SELECT " + macroSelectColumns + ` FROM macros m ORDER BY m.sort_order, m.id`)
	if err != nil {
		return nil, fmt.Errorf("list macros: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var macros []model.Macro
	for rows.Next() {
		macro, scanErr := scanMacro(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan macro: %w", scanErr)
		}
		macros = append(macros, macro)
	}
	if macros == nil {
		macros = []model.Macro{}
	}
	return macros, rows.Err()
}

const macroSelectColumns = `m.id, m.name, m.command, COALESCE(m.file_path, ''), COALESCE(m.shortcut, ''), m.delay_ms,
		COALESCE(m.group_id, (SELECT id FROM macro_groups WHERE is_default = 1 ORDER BY id LIMIT 1), 0),
		m.sort_order, m.created_at`

type macroScanner interface {
	Scan(dest ...any) error
}

func scanMacro(scanner macroScanner) (model.Macro, error) {
	var macro model.Macro
	var createdAt string
	err := scanner.Scan(&macro.ID, &macro.Name, &macro.Command, &macro.FilePath, &macro.Shortcut,
		&macro.DelayMs, &macro.GroupID, &macro.SortOrder, &createdAt)
	if err != nil {
		return model.Macro{}, err
	}
	macro.CreatedAt, err = time.Parse("2006-01-02 15:04:05", createdAt)
	if err != nil {
		return model.Macro{}, fmt.Errorf("parse created_at: %w", err)
	}
	return macro, nil
}

func GetMacro(db *sql.DB, id int64) (*model.Macro, error) {
	macro, err := scanMacro(db.QueryRow("SELECT "+macroSelectColumns+" FROM macros m WHERE m.id = ?", id))
	if err != nil {
		return nil, fmt.Errorf("get macro: %w", err)
	}
	return &macro, nil
}

func UpdateMacro(db *sql.DB, m model.Macro) error {
	groupID, err := resolveMacroGroupID(db, m.GroupID)
	if err != nil {
		return fmt.Errorf("update macro: %w", err)
	}
	_, err = db.Exec(
		"UPDATE macros SET name=?, command=?, file_path=?, shortcut=?, delay_ms=?, group_id=?, sort_order=? WHERE id=?",
		m.Name, m.Command, m.FilePath, m.Shortcut, m.DelayMs, groupID, m.SortOrder, m.ID,
	)
	if err != nil {
		return fmt.Errorf("update macro: %w", err)
	}
	return nil
}

func DeleteMacro(db *sql.DB, id int64) error {
	_, err := db.Exec("DELETE FROM macros WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete macro: %w", err)
	}
	return nil
}

func resolveMacroGroupID(db *sql.DB, groupID int64) (int64, error) {
	if groupID <= 0 {
		return DefaultMacroGroupID(db)
	}
	var resolved int64
	if err := db.QueryRow("SELECT id FROM macro_groups WHERE id = ?", groupID).Scan(&resolved); err != nil {
		return 0, fmt.Errorf("resolve macro group: %w", err)
	}
	return resolved, nil
}

func DefaultMacroGroupID(db *sql.DB) (int64, error) {
	var id int64
	if err := db.QueryRow("SELECT id FROM macro_groups WHERE is_default = 1 ORDER BY id LIMIT 1").Scan(&id); err != nil {
		return 0, fmt.Errorf("find default macro group: %w", err)
	}
	return id, nil
}
