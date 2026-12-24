package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/store"
)

func writeMacroTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestMacroServiceFileMacroCRUDAndValidation(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMacroService(db, nil, testutil.NewTestLogger())
	path := filepath.Join(t.TempDir(), "run.sh")

	created, err := service.Create(model.MacroInput{Name: "file macro", FilePath: "  " + path + "  "})
	require.NoError(t, err)
	assert.Empty(t, created.Command)
	assert.Equal(t, path, created.FilePath)

	updatedPath := filepath.Join(t.TempDir(), "updated.sh")
	created.FilePath = updatedPath
	require.NoError(t, service.Update(model.MacroInputFrom(*created)))
	macros, err := service.List()
	require.NoError(t, err)
	require.Len(t, macros, 1)
	assert.Equal(t, updatedPath, macros[0].FilePath)

	tests := []struct {
		name     string
		filePath string
	}{
		{name: "invalid path", filePath: "."},
		{name: "nul path", filePath: "bad\x00path"},
		{name: "oversized path", filePath: strings.Repeat("x", maxMacroFilePathBytes+1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, createErr := service.Create(model.MacroInput{Name: "invalid", FilePath: test.filePath})
			require.Error(t, createErr)
		})
	}
}

func TestMacroServiceExecuteByIDReadsFileEachRun(t *testing.T) {
	db := testutil.NewTestDB(t)
	require.NoError(t, store.SetAuditEnabled(db, true))
	service := NewMacroService(db, nil, testutil.NewTestLogger())
	writer := &recordingMacroWriter{}
	service.terminals = writer
	path := filepath.Join(t.TempDir(), "run.sh")
	writeMacroTestFile(t, path, "echo file-one\r\nprintf next\r")
	created, err := service.Create(model.MacroInput{
		Name: "deploy", Command: "echo fallback", FilePath: path,
	})
	require.NoError(t, err)

	require.NoError(t, service.ExecuteByID("term-1", created.ID))
	assert.Equal(t, []string{"echo file-one\nprintf next\n"}, writer.writes)

	writeMacroTestFile(t, path, "echo file-two")
	require.NoError(t, service.ExecuteByID("term-1", created.ID))
	assert.Equal(t, []string{"echo file-one\nprintf next\n", "echo file-two\n"}, writer.writes)

	events, err := store.ListAuditEvents(db, model.AuditFilter{Action: "macro_execute", Limit: 10})
	require.NoError(t, err)
	require.Len(t, events, 2)
	assert.Equal(t, "宏文件执行", events[0].Summary)
}

func TestMacroServiceExecuteByIDRejectsInvalidFilesAndIDs(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMacroService(db, nil, testutil.NewTestLogger())
	writer := &recordingMacroWriter{}
	service.terminals = writer
	require.ErrorContains(t, service.ExecuteByID("term-1", 0), "invalid macro id")
	require.ErrorContains(t, service.ExecuteByID("term-1", 999), "load macro")

	missing, err := service.Create(model.MacroInput{
		Name: "missing", FilePath: filepath.Join(t.TempDir(), "missing.sh"),
	})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", missing.ID), "read macro file")

	dir, err := service.Create(model.MacroInput{Name: "dir", FilePath: t.TempDir()})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", dir.ID), "not a regular file")

	oversizedPath := filepath.Join(t.TempDir(), "oversized.sh")
	writeMacroTestFile(t, oversizedPath, strings.Repeat("x", maxMacroCommandBytes+1))
	oversized, err := service.Create(model.MacroInput{Name: "oversized", FilePath: oversizedPath})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", oversized.ID), "exceeds")

	dangerousPath := filepath.Join(t.TempDir(), "dangerous.sh")
	writeMacroTestFile(t, dangerousPath, "echo safe\nrm -rf /\n")
	dangerous, err := service.Create(model.MacroInput{Name: "dangerous", FilePath: dangerousPath})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", dangerous.ID), "macro blocked")

	_, err = db.Exec("PRAGMA ignore_check_constraints = ON")
	require.NoError(t, err)
	tampered, err := store.CreateMacro(db, model.Macro{Name: "tampered", FilePath: "bad\x00path"})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", tampered.ID), "invalid macro file path")
	assert.Empty(t, writer.writes)
}

func TestMacroServiceExecuteByIDRequiresTerminalService(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMacroService(db, nil, testutil.NewTestLogger())
	path := filepath.Join(t.TempDir(), "run.sh")
	writeMacroTestFile(t, path, "echo ok")
	created, err := service.Create(model.MacroInput{Name: "run", FilePath: path})
	require.NoError(t, err)
	require.ErrorContains(t, service.ExecuteByID("term-1", created.ID), "no terminal service")
}
