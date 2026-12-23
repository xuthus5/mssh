package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

func decodeSnapshot(content []byte, data *ExportData) error {
	*data = ExportData{}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(data); err != nil {
		return fmt.Errorf("decode snapshot: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("decode snapshot: trailing JSON value")
	}
	for _, table := range backupTables {
		if _, ok := data.Tables[table]; !ok {
			if table == "macro_groups" {
				continue
			}
			return fmt.Errorf("snapshot table %s is required", table)
		}
	}
	if err := normalizeSnapshotNumbers(data); err != nil {
		return err
	}
	return nil
}

func migrateLegacyMacroSnapshot(data ExportData) ExportData {
	tables := make(map[string][]map[string]any, len(data.Tables))
	for table, rows := range data.Tables {
		tables[table] = rows
	}
	legacy := len(tables["macro_groups"]) == 0
	if legacy {
		tables["macro_groups"] = []map[string]any{legacyDefaultMacroGroupRow()}
	}
	macros := make([]map[string]any, len(tables["macros"]))
	for index, row := range tables["macros"] {
		migrated := make(map[string]any, len(row)+1)
		for column, value := range row {
			migrated[column] = value
		}
		if _, exists := migrated["group_id"]; legacy && !exists {
			migrated["group_id"] = int64(1)
		}
		macros[index] = migrated
	}
	tables["macros"] = macros
	return ExportData{Tables: tables}
}
