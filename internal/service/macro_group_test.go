package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
)

func TestMacroServiceGroupCRUDAndMigration(t *testing.T) {
	db := testutil.NewTestDB(t)
	svc := NewMacroService(db, nil, testutil.NewTestLogger())

	groups, err := svc.ListGroups()
	require.NoError(t, err)
	require.Len(t, groups, 1)
	assert.Equal(t, model.DefaultMacroGroupName, groups[0].Name)
	assert.True(t, groups[0].IsDefault)

	created, err := svc.CreateGroup(model.MacroGroupInput{Name: "发布流程", SortOrder: 2})
	require.NoError(t, err)
	require.NotZero(t, created.ID)
	assert.False(t, created.IsDefault)

	created.Name = "发布"
	err = svc.UpdateGroup(model.MacroGroupInput{ID: created.ID, Name: created.Name, SortOrder: 3})
	require.NoError(t, err)

	macro, err := svc.Create(model.MacroInput{
		Name: "deploy", Command: "echo deploy", GroupID: created.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, created.ID, macro.GroupID)

	require.NoError(t, svc.DeleteGroup(created.ID))
	macros, err := svc.List()
	require.NoError(t, err)
	require.Len(t, macros, 1)
	assert.Equal(t, groups[0].ID, macros[0].GroupID)
	assert.Equal(t, "echo deploy", macros[0].Command)

	require.ErrorContains(t, svc.DeleteGroup(groups[0].ID), "default group cannot be deleted")
	assert.Error(t, svc.UpdateGroup(model.MacroGroupInput{ID: groups[0].ID, Name: "renamed"}))
}

func TestMacroServiceGroupValidation(t *testing.T) {
	svc := NewMacroService(testutil.NewTestDB(t), nil, testutil.NewTestLogger())

	_, err := svc.CreateGroup(model.MacroGroupInput{Name: " "})
	require.Error(t, err)
	_, err = svc.CreateGroup(model.MacroGroupInput{Name: "bad\x00name"})
	require.Error(t, err)
	_, err = svc.CreateGroup(model.MacroGroupInput{Name: "group", SortOrder: -1})
	require.Error(t, err)
	require.Error(t, svc.UpdateGroup(model.MacroGroupInput{ID: 0, Name: "group"}))
	require.Error(t, svc.DeleteGroup(0))
}

func TestMacroServiceNormalizesMultilineCommands(t *testing.T) {
	svc := NewMacroService(testutil.NewTestDB(t), nil, testutil.NewTestLogger())

	created, err := svc.Create(model.MacroInput{
		Name: "multiline", Command: "  echo one\r\necho two\r  ",
	})
	require.NoError(t, err)
	assert.Equal(t, "  echo one\necho two\n  ", created.Command)

	created.Command = "echo three\r\necho four\r\n"
	require.NoError(t, svc.Update(model.MacroInputFrom(*created)))
	macros, err := svc.List()
	require.NoError(t, err)
	require.Len(t, macros, 1)
	assert.Equal(t, "echo three\necho four\n", macros[0].Command)
}
