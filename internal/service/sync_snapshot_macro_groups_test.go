package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/service/testutil"
)

func TestDecodeSnapshotMigratesLegacyMacroTables(t *testing.T) {
	db := testutil.NewTestDB(t)
	_, err := db.Exec("INSERT INTO macros (name, command) VALUES ('legacy', 'echo legacy')")
	require.NoError(t, err)
	data, err := newTestSyncService(db, syncTestMasterKey).snapshot()
	require.NoError(t, err)
	delete(data.Tables, "macro_groups")
	for _, row := range data.Tables["macros"] {
		delete(row, "group_id")
		delete(row, "file_path")
	}
	content, err := json.Marshal(data)
	require.NoError(t, err)

	var decoded ExportData
	require.NoError(t, decodeSnapshot(content, &decoded))
	decoded = migrateLegacyMacroSnapshot(decoded)
	require.Len(t, decoded.Tables["macro_groups"], 1)
	group := decoded.Tables["macro_groups"][0]
	assert.Equal(t, int64(1), group["id"])
	assert.Equal(t, "默认分组", group["name"])
	assert.Equal(t, int64(1), group["is_default"])
	assert.Equal(t, int64(0), group["sort_order"])
	require.Len(t, decoded.Tables["macros"], 1)
	assert.Equal(t, int64(1), decoded.Tables["macros"][0]["group_id"])
	require.NoError(t, validateSnapshot(db, decoded))
}

func TestDecodeSyncArtifactMigratesLegacyMacroGroupsAfterFingerprint(t *testing.T) {
	db := testutil.NewTestDB(t)
	_, err := db.Exec("INSERT INTO macros (name, command) VALUES ('legacy', 'echo legacy')")
	require.NoError(t, err)
	service := newTestSyncService(db, syncTestMasterKey)
	data, err := service.snapshot()
	require.NoError(t, err)
	delete(data.Tables, "macro_groups")
	for _, row := range data.Tables["macros"] {
		delete(row, "group_id")
	}
	content, err := encodeSyncArtifact(data, syncTestMasterKey, syncArtifactMetadata{
		SnapshotFingerprint: mustFingerprint(t, data), CreatedAt: time.Now().UTC(),
	}, nil)
	require.NoError(t, err)

	artifact, err := decodeSyncArtifact(content, syncTestMasterKey)
	require.NoError(t, err)
	require.Len(t, artifact.Data.Tables["macro_groups"], 1)
	require.Len(t, artifact.Data.Tables["macros"], 1)
	assert.Equal(t, int64(1), artifact.Data.Tables["macros"][0]["group_id"])
	require.NoError(t, validateSnapshot(db, artifact.Data))
}

func TestDecodeSnapshotPreservesCurrentMacroGroups(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := newTestSyncService(db, syncTestMasterKey)
	data, err := service.snapshot()
	require.NoError(t, err)
	data.Tables["macro_groups"] = append(data.Tables["macro_groups"], map[string]any{
		"id": int64(2), "name": "release", "is_default": int64(0), "sort_order": int64(1),
		"created_at": "2026-01-01 00:00:00", "updated_at": "2026-01-01 00:00:00",
	})
	data.Tables["macros"] = []map[string]any{{
		"id": int64(1), "name": "deploy", "command": "", "file_path": "/opt/mssh/deploy.sh", "shortcut": "", "delay_ms": int64(0),
		"group_id": int64(2), "sort_order": int64(0), "created_at": "2026-01-01 00:00:00",
	}}
	content, err := json.Marshal(data)
	require.NoError(t, err)
	var decoded ExportData
	require.NoError(t, decodeSnapshot(content, &decoded))
	require.Len(t, decoded.Tables["macro_groups"], 2)
	assert.Equal(t, int64(2), decoded.Tables["macros"][0]["group_id"])
	require.NoError(t, validateSnapshot(db, decoded))
}

func TestRestoreSnapshotIncludesMacroGroupsAndMacros(t *testing.T) {
	source := testutil.NewTestDB(t)
	service := newTestSyncService(source, syncTestMasterKey)
	data, err := service.snapshot()
	require.NoError(t, err)
	data.Tables["macro_groups"] = append(data.Tables["macro_groups"], map[string]any{
		"id": int64(2), "name": "release", "is_default": int64(0), "sort_order": int64(1),
		"created_at": "2026-01-01 00:00:00", "updated_at": "2026-01-01 00:00:00",
	})
	data.Tables["macros"] = []map[string]any{{
		"id": int64(1), "name": "deploy", "command": "", "file_path": "/opt/mssh/deploy.sh", "shortcut": "", "delay_ms": int64(0),
		"group_id": int64(2), "sort_order": int64(0), "created_at": "2026-01-01 00:00:00",
	}}
	require.NoError(t, validateSnapshot(source, data))
	require.NoError(t, service.restore(data))

	var groupName string
	require.NoError(t, source.QueryRow("SELECT name FROM macro_groups WHERE id = 2").Scan(&groupName))
	assert.Equal(t, "release", groupName)
	var groupID int64
	require.NoError(t, source.QueryRow("SELECT group_id FROM macros WHERE id = 1").Scan(&groupID))
	assert.Equal(t, int64(2), groupID)
	var command, filePath string
	require.NoError(t, source.QueryRow("SELECT command, file_path FROM macros WHERE id = 1").Scan(&command, &filePath))
	assert.Empty(t, command)
	assert.Equal(t, "/opt/mssh/deploy.sh", filePath)
}

func TestValidateSnapshotRejectsInvalidMacroGroups(t *testing.T) {
	db := testutil.NewTestDB(t)
	base, err := newTestSyncService(db, syncTestMasterKey).snapshot()
	require.NoError(t, err)
	tests := []struct {
		name  string
		field string
		value any
	}{
		{name: "invalid id", field: "id", value: int64(0)},
		{name: "empty name", field: "name", value: " "},
		{name: "oversized name", field: "name", value: strings.Repeat("g", maxMacroNameRunes+1)},
		{name: "invalid default flag", field: "is_default", value: int64(2)},
		{name: "negative sort order", field: "sort_order", value: int64(-1)},
		{name: "oversized sort order", field: "sort_order", value: int64(maxMacroSortOrder + 1)},
		{name: "invalid created at", field: "created_at", value: "invalid"},
		{name: "wrong updated at type", field: "updated_at", value: int64(1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rows := append([]map[string]any(nil), base.Tables["macro_groups"]...)
			row := snapshotMacroGroupRow(2, "release", false, 1)
			row[test.field] = test.value
			rows = append(rows, row)
			expected := test.field
			if test.field == "sort_order" {
				expected = "sort order"
			}
			require.ErrorContains(t, validateSnapshot(db, snapshotWithMacroTables(base, rows, nil)), expected)
		})
	}
}

func TestValidateSnapshotRejectsInvalidMacroGroupSets(t *testing.T) {
	db := testutil.NewTestDB(t)
	base, err := newTestSyncService(db, syncTestMasterKey).snapshot()
	require.NoError(t, err)
	tests := []struct {
		name   string
		groups []map[string]any
	}{
		{name: "empty", groups: []map[string]any{}},
		{name: "missing default", groups: []map[string]any{snapshotMacroGroupRow(2, "release", false, 0)}},
		{name: "multiple defaults", groups: []map[string]any{
			snapshotMacroGroupRow(1, "默认分组", true, 0), snapshotMacroGroupRow(2, "默认分组", true, 1),
		}},
		{name: "default renamed", groups: []map[string]any{snapshotMacroGroupRow(1, "custom", true, 0)}},
		{name: "duplicate id", groups: []map[string]any{
			snapshotMacroGroupRow(1, "默认分组", true, 0), snapshotMacroGroupRow(1, "release", false, 1),
		}},
		{name: "duplicate name", groups: []map[string]any{
			snapshotMacroGroupRow(1, "默认分组", true, 0), snapshotMacroGroupRow(2, "默认分组", false, 1),
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Error(t, validateSnapshot(db, snapshotWithMacroTables(base, test.groups, nil)))
		})
	}
}

func TestValidateSnapshotRejectsInvalidMacroRows(t *testing.T) {
	db := testutil.NewTestDB(t)
	base, err := newTestSyncService(db, syncTestMasterKey).snapshot()
	require.NoError(t, err)
	groups := []map[string]any{snapshotMacroGroupRow(1, "默认分组", true, 0), snapshotMacroGroupRow(2, "release", false, 1)}
	tests := []struct {
		name  string
		field string
		value any
	}{
		{name: "invalid id", field: "id", value: int64(0)},
		{name: "empty name", field: "name", value: " "},
		{name: "empty command", field: "command", value: " "},
		{name: "invalid file path", field: "file_path", value: "bad\x00path"},
		{name: "invalid shortcut", field: "shortcut", value: int64(1)},
		{name: "negative delay", field: "delay_ms", value: int64(-1)},
		{name: "missing group", field: "group_id", value: int64(999)},
		{name: "negative sort order", field: "sort_order", value: int64(-1)},
		{name: "invalid created at", field: "created_at", value: "invalid"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			row := snapshotMacroRow(10, 1)
			row[test.field] = test.value
			require.Error(t, validateSnapshot(db, snapshotWithMacroTables(base, groups, []map[string]any{row})))
		})
	}
}

func TestValidateSnapshotRejectsDuplicateAndMissingMacroIDs(t *testing.T) {
	db := testutil.NewTestDB(t)
	base, err := newTestSyncService(db, syncTestMasterKey).snapshot()
	require.NoError(t, err)
	groups := []map[string]any{snapshotMacroGroupRow(1, "默认分组", true, 0)}
	require.ErrorContains(t, validateSnapshot(db, snapshotWithMacroTables(base, groups, []map[string]any{
		snapshotMacroRow(10, 1), snapshotMacroRow(10, 1),
	})), "duplicate macro id")

	missing := snapshotMacroRow(11, 1)
	delete(missing, "group_id")
	require.ErrorContains(t, validateSnapshot(db, snapshotWithMacroTables(base, groups, []map[string]any{missing})), "group_id")
}

func snapshotMacroGroupRow(id int64, name string, isDefault bool, sortOrder int64) map[string]any {
	defaultValue := int64(0)
	if isDefault {
		defaultValue = 1
	}
	return map[string]any{
		"id": id, "name": name, "is_default": defaultValue, "sort_order": sortOrder,
		"created_at": "2026-01-01 00:00:00", "updated_at": "2026-01-01 00:00:00",
	}
}

func snapshotMacroRow(id, groupID int64) map[string]any {
	return map[string]any{
		"id": id, "name": "deploy", "command": "echo ok", "file_path": "", "shortcut": "", "delay_ms": int64(0),
		"group_id": groupID, "sort_order": int64(0), "created_at": "2026-01-01 00:00:00",
	}
}

func snapshotWithMacroTables(base ExportData, groups, macros []map[string]any) ExportData {
	tables := cloneSnapshotTables(base.Tables)
	tables["macro_groups"] = groups
	if macros == nil {
		macros = []map[string]any{}
	}
	tables["macros"] = macros
	return ExportData{Tables: tables}
}
