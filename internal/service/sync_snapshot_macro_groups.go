package service

import (
	"fmt"

	"github.com/xuthus5/mssh/internal/model"
)

func legacyDefaultMacroGroupRow() map[string]any {
	return map[string]any{
		"id": int64(1), "name": model.DefaultMacroGroupName, "is_default": int64(1), "sort_order": int64(0),
		"created_at": "2006-01-02 15:04:05", "updated_at": "2006-01-02 15:04:05",
	}
}

func validateSnapshotMacroGroups(rows []map[string]any) error {
	if len(rows) == 0 {
		return fmt.Errorf("table macro_groups must contain a default group")
	}
	groups := make(map[int64]model.MacroGroup, len(rows))
	names := make(map[string]struct{}, len(rows))
	defaultCount := 0
	for index, row := range rows {
		group, err := snapshotMacroGroupFromRow(row)
		if err != nil {
			return fmt.Errorf("table macro_groups row %d: %w", index, err)
		}
		if _, duplicate := groups[group.ID]; duplicate {
			return fmt.Errorf("table macro_groups row %d: duplicate group id %d", index, group.ID)
		}
		if err := validateSnapshotMacroGroup(group); err != nil {
			return fmt.Errorf("table macro_groups row %d: %w", index, err)
		}
		if _, duplicate := names[group.Name]; duplicate {
			return fmt.Errorf("table macro_groups row %d: duplicate group name %q", index, group.Name)
		}
		if group.IsDefault {
			defaultCount++
		}
		groups[group.ID] = group
		names[group.Name] = struct{}{}
	}
	if defaultCount != 1 {
		return fmt.Errorf("table macro_groups must contain exactly one default group")
	}
	return nil
}

func snapshotMacroGroupFromRow(row map[string]any) (model.MacroGroup, error) {
	var group model.MacroGroup
	var err error
	if group.ID, err = snapshotInt64Field(row, "id"); err != nil {
		return model.MacroGroup{}, err
	}
	if group.Name, err = snapshotStringField(row, "name"); err != nil {
		return model.MacroGroup{}, err
	}
	if group.IsDefault, err = snapshotBoolIntegerField(row, "is_default"); err != nil {
		return model.MacroGroup{}, err
	}
	if group.SortOrder, err = snapshotIntField(row, "sort_order"); err != nil {
		return model.MacroGroup{}, err
	}
	if group.CreatedAt, err = snapshotTimeField(row, "created_at"); err != nil {
		return model.MacroGroup{}, err
	}
	group.UpdatedAt, err = snapshotTimeField(row, "updated_at")
	return group, err
}

func validateSnapshotMacroGroup(group model.MacroGroup) error {
	if group.ID <= 0 {
		return fmt.Errorf("invalid group id")
	}
	if err := validateMacroGroupPayload(group); err != nil {
		return err
	}
	if group.IsDefault && group.Name != model.DefaultMacroGroupName {
		return fmt.Errorf("default group must be named %q", model.DefaultMacroGroupName)
	}
	return nil
}

func validateSnapshotMacros(rows []map[string]any) error {
	seen := make(map[int64]struct{}, len(rows))
	for index, row := range rows {
		macro, err := snapshotMacroFromRow(row)
		if err != nil {
			return fmt.Errorf("table macros row %d: %w", index, err)
		}
		if _, duplicate := seen[macro.ID]; duplicate {
			return fmt.Errorf("table macros row %d: duplicate macro id %d", index, macro.ID)
		}
		if err := validateSnapshotMacro(macro); err != nil {
			return fmt.Errorf("table macros row %d: %w", index, err)
		}
		seen[macro.ID] = struct{}{}
	}
	return nil
}

func snapshotMacroFromRow(row map[string]any) (model.Macro, error) {
	var macro model.Macro
	var err error
	if macro.ID, err = snapshotInt64Field(row, "id"); err != nil {
		return model.Macro{}, err
	}
	if macro.Name, err = snapshotStringField(row, "name"); err != nil {
		return model.Macro{}, err
	}
	if macro.Command, err = snapshotStringField(row, "command"); err != nil {
		return model.Macro{}, err
	}
	if macro.FilePath, err = snapshotOptionalStringField(row, "file_path"); err != nil {
		return model.Macro{}, err
	}
	if macro.Shortcut, err = snapshotNullableStringField(row, "shortcut"); err != nil {
		return model.Macro{}, err
	}
	if macro.DelayMs, err = snapshotIntField(row, "delay_ms"); err != nil {
		return model.Macro{}, err
	}
	if macro.GroupID, err = snapshotInt64Field(row, "group_id"); err != nil {
		return model.Macro{}, err
	}
	if macro.SortOrder, err = snapshotIntField(row, "sort_order"); err != nil {
		return model.Macro{}, err
	}
	macro.CreatedAt, err = snapshotTimeField(row, "created_at")
	return macro, err
}

func validateSnapshotMacro(macro model.Macro) error {
	if macro.ID <= 0 {
		return fmt.Errorf("invalid macro id")
	}
	if macro.GroupID <= 0 {
		return fmt.Errorf("invalid macro group id")
	}
	return validateMacroPayload(macro)
}

func validateSnapshotMacroReferences(groups, macros []map[string]any) error {
	groupIDs := make(map[int64]struct{}, len(groups))
	for _, row := range groups {
		id, err := snapshotInt64Field(row, "id")
		if err != nil {
			return err
		}
		groupIDs[id] = struct{}{}
	}
	for index, row := range macros {
		groupID, err := snapshotInt64Field(row, "group_id")
		if err != nil {
			return fmt.Errorf("table macros row %d: %w", index, err)
		}
		if _, exists := groupIDs[groupID]; !exists {
			return fmt.Errorf("table macros row %d references missing group %d", index, groupID)
		}
	}
	return nil
}
