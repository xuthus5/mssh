package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/store"
)

type recordingMacroWriter struct {
	writes []string
}

func (writer *recordingMacroWriter) Write(_ string, data string) (int, error) {
	writer.writes = append(writer.writes, data)
	return len(data), nil
}

func (writer *recordingMacroWriter) Close(string) error { return nil }

func TestMacroServiceExecuteSendsWholeScriptWithOneTrailingEnter(t *testing.T) {
	tests := []struct {
		name     string
		command  string
		expected string
	}{
		{name: "adds enter to script without newline", command: "echo one\necho two", expected: "echo one\necho two\n"},
		{name: "does not duplicate trailing newline", command: "echo one\necho two\n", expected: "echo one\necho two\n"},
		{name: "normalizes CRLF and CR", command: "echo one\r\necho two\r", expected: "echo one\necho two\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := testutil.NewTestDB(t)
			writer := &recordingMacroWriter{}
			service := NewMacroService(db, nil, testutil.NewTestLogger())
			service.terminals = writer

			require.NoError(t, service.Execute("term-1", test.command))
			assert.Equal(t, []string{test.expected}, writer.writes)
		})
	}
}

func TestMacroServiceExecuteBlocksEveryLogicalLine(t *testing.T) {
	db := testutil.NewTestDB(t)
	settings := defaultAISettings()
	settings.Security.DenyPatterns = []string{`forbidden-command`}
	require.NoError(t, store.SaveAISettings(db, settings))
	service := NewMacroService(db, nil, testutil.NewTestLogger())
	service.terminals = &recordingMacroWriter{}

	err := service.Execute("term-1", "echo safe\nforbidden-command\n")
	require.ErrorContains(t, err, "macro blocked")
}

func TestMacroCommandWithEnterOnlyAppendsWhenMissing(t *testing.T) {
	assert.Equal(t, "echo one\n", macroCommandWithEnter("echo one"))
	assert.Equal(t, "echo one\n", macroCommandWithEnter("echo one\n"))
}

func TestMacroCommandBlockedReturnsBuiltinReason(t *testing.T) {
	settings := model.AISecuritySettings{}
	assert.NotEmpty(t, macroCommandBlocked("echo safe\nrm -rf /", settings))
	assert.Empty(t, macroCommandBlocked("echo safe\nls", settings))
}
