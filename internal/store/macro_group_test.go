package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
)

func TestMacroGroupsCRUDAndDeleteMovesMacros(t *testing.T) {
	db := setupTestDB(t)
	groups, err := ListMacroGroups(db)
	require.NoError(t, err)
	require.Len(t, groups, 1)
	defaultGroup := groups[0]
	assert.True(t, defaultGroup.IsDefault)
	assert.Equal(t, model.DefaultMacroGroupName, defaultGroup.Name)

	created, err := CreateMacroGroup(db, model.MacroGroup{Name: "deploy", SortOrder: 2})
	require.NoError(t, err)
	created.Name = "release"
	require.NoError(t, UpdateMacroGroup(db, *created))

	macro, err := CreateMacro(db, model.Macro{Name: "run", Command: "echo ok", GroupID: created.ID})
	require.NoError(t, err)
	assert.Equal(t, created.ID, macro.GroupID)

	require.NoError(t, DeleteMacroGroup(db, created.ID))
	macros, err := ListMacros(db)
	require.NoError(t, err)
	require.Len(t, macros, 1)
	assert.Equal(t, defaultGroup.ID, macros[0].GroupID)
	assert.Error(t, UpdateMacroGroup(db, model.MacroGroup{ID: defaultGroup.ID, Name: "changed"}))
	assert.ErrorContains(t, DeleteMacroGroup(db, defaultGroup.ID), "default group cannot be deleted")
}

func TestMacroGroupOperationsReportErrors(t *testing.T) {
	db := setupTestDB(t)
	require.ErrorContains(t, UpdateMacroGroup(db, model.MacroGroup{ID: 999, Name: "missing"}), "not found or protected")
	require.ErrorContains(t, DeleteMacroGroup(db, 999), "find group")
	require.NoError(t, db.Close())
	_, err := ListMacroGroups(db)
	require.Error(t, err)
	_, err = CreateMacroGroup(db, model.MacroGroup{Name: "closed"})
	require.Error(t, err)
}

func TestCreateMacroResolvesDefaultAndRejectsMissingGroup(t *testing.T) {
	db := setupTestDB(t)
	defaultID, err := DefaultMacroGroupID(db)
	require.NoError(t, err)

	created, err := CreateMacro(db, model.Macro{Name: "default", Command: "echo ok"})
	require.NoError(t, err)
	assert.Equal(t, defaultID, created.GroupID)

	_, err = CreateMacro(db, model.Macro{Name: "missing", Command: "echo ok", GroupID: 999})
	require.ErrorContains(t, err, "resolve macro group")
}

func TestMacroGroupSchemaMigratesLegacyMacros(t *testing.T) {
	db := setupTestDB(t)
	defaultID, err := DefaultMacroGroupID(db)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE legacy_macros_backup AS SELECT id, name, command, shortcut, delay_ms, sort_order, created_at FROM macros`)
	require.NoError(t, err)
	_, err = db.Exec(`DROP TABLE macros`)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE macros (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, command TEXT NOT NULL,
		shortcut TEXT, delay_ms INTEGER NOT NULL DEFAULT 0, sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO macros (name, command) VALUES ('legacy', 'echo legacy')`)
	require.NoError(t, err)
	_, err = db.Exec(`DROP TABLE legacy_macros_backup`)
	require.NoError(t, err)

	require.NoError(t, InitializeSchema(db))
	macros, err := ListMacros(db)
	require.NoError(t, err)
	require.Len(t, macros, 1)
	assert.Equal(t, defaultID, macros[0].GroupID)
	assert.Empty(t, macros[0].FilePath)
}
