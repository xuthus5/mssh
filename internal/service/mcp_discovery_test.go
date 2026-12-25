package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/mcp"
	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/store"
)

func TestMCPToolsDefinition(t *testing.T) {
	tools := mcpTools()
	require.Len(t, tools, 4)
	names := make(map[string]bool)
	for _, tool := range tools {
		names[tool.Name] = true
		assert.NotEmpty(t, tool.Description)
		assert.Equal(t, "object", tool.InputSchema["type"])
	}
	for _, name := range []string{mcpToolListSessions, mcpToolListMacros, mcpToolExec, mcpToolRunMacro} {
		assert.True(t, names[name])
	}
	assert.Equal(t, []string{"session_id", "command"}, tools[2].InputSchema["required"])
	assert.Equal(t, []string{"session_id", "macro_id"}, tools[3].InputSchema["required"])
}

func TestMCPDiscoveryListsSessionsAndFiltersSensitiveFields(t *testing.T) {
	service, db := newMCPDiscoveryFixture(t)
	session, err := store.CreateSession(db, model.Session{Name: "Prod API", Host: "prod.example", Port: 22, Username: "deploy", Password: "secret", AuthMethod: model.AuthPassword, KeepAlive: 30})
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE sessions SET notes = 'private note', startup_command = 'secret startup' WHERE id = ?`, session.ID)
	require.NoError(t, err)
	folder := service.sessions.conns
	assert.NotNil(t, folder)

	result := service.listSessionsTool(json.RawMessage(`{}`))
	require.False(t, result.IsError)
	var summaries []model.MCPSessionSummary
	encodeDecodeJSON(t, result.StructuredContent, &summaries)
	require.Len(t, summaries, 1)
	assert.Equal(t, "prod.example", summaries[0].Host)
	assert.Equal(t, "deploy", summaries[0].Username)
	assert.NotContains(t, mcpMustJSON(t, result.StructuredContent), "secret")

	filtered := service.listSessionsTool(json.RawMessage(`{"query":"prod api"}`))
	require.False(t, filtered.IsError)
	filtered = service.listSessionsTool(json.RawMessage(`{"query":"missing"}`))
	require.False(t, filtered.IsError)
	summaries = nil
	encodeDecodeJSON(t, filtered.StructuredContent, &summaries)
	assert.Empty(t, summaries)

	invalid := service.listSessionsTool(json.RawMessage(`{"folder_id":0}`))
	assert.True(t, invalid.IsError)
	unknown := service.listSessionsTool(json.RawMessage(`{"unknown":true}`))
	assert.True(t, unknown.IsError)
}

func TestMCPDiscoveryListsMacrosWithoutPaths(t *testing.T) {
	service, db := newMCPDiscoveryFixture(t)
	group, err := store.CreateMacroGroup(db, model.MacroGroup{Name: "Deploy", SortOrder: 1})
	require.NoError(t, err)
	_, err = store.CreateMacro(db, model.Macro{Name: "inline", Command: "echo secret-token", GroupID: group.ID, Shortcut: "s"})
	require.NoError(t, err)
	_, err = store.CreateMacro(db, model.Macro{Name: "file macro", FilePath: "/private/local/script.sh", GroupID: group.ID})
	require.NoError(t, err)

	result := service.listMacrosTool(json.RawMessage(`{}`))
	require.False(t, result.IsError)
	var groups []model.MCPMacroGroup
	encodeDecodeJSON(t, result.StructuredContent, &groups)
	require.Len(t, groups, 2)
	assert.Equal(t, "默认分组", groups[0].Name)
	assert.Equal(t, "Deploy", groups[1].Name)
	require.Len(t, groups[1].Macros, 2)
	assert.True(t, groups[1].Macros[1].FileBacked)
	assert.NotContains(t, mcpMustJSON(t, result.StructuredContent), "/private/local/script.sh")

	filtered := service.listMacrosTool(json.RawMessage(`{"group_id":` + jsonNumber(group.ID) + `,"query":"file"}`))
	require.False(t, filtered.IsError)
	encodeDecodeJSON(t, filtered.StructuredContent, &groups)
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Macros, 1)
	assert.Equal(t, "file macro", groups[0].Macros[0].Name)

	for _, raw := range []string{`{"group_id":0}`, `{"unknown":1}`} {
		assert.True(t, service.listMacrosTool(json.RawMessage(raw)).IsError)
	}
}

func TestMCPUtilValidationPreviewAndOutput(t *testing.T) {
	assert.Empty(t, commandDigest("") == commandDigest("x"))
	assert.Equal(t, commandDigest("abc"), commandDigest("abc"))
	assert.Contains(t, commandPreview("echo password=secret", nil), "[REDACTED]")
	assert.LessOrEqual(t, len(commandPreview(string(make([]byte, 300)), nil)), mcpCommandPreviewMax)
	assert.Equal(t, "abc", truncateMCPText("abc", 0))
	assert.Equal(t, "abc", truncateMCPText("abc", -1))
	multi := string([]byte{0xe4, 0xb8, 0xad})
	assert.Equal(t, "", truncateMCPText(multi, 1))
	assert.Error(t, validateMCPCommand(" "))
	assert.Error(t, validateMCPCommand("a\x00b"))
	assert.Error(t, validateMCPCommand(string(make([]byte, maxMacroCommandBytes+1))))
	assert.NoError(t, validateMCPCommand("echo ok"))
	assert.Equal(t, 30, resolveMCPTimeout(30, 0))
	assert.Equal(t, 30, resolveMCPTimeout(30, 50))
	assert.Equal(t, 10, resolveMCPTimeout(30, 10))
	assert.Error(t, validateMCPTimeout(-1, 30))
	assert.Error(t, validateMCPTimeout(31, 30))
	assert.NoError(t, validateMCPTimeout(0, 30))
	assert.Equal(t, "  raw\n\t", sanitizeAndRedact("  raw\n\t", model.AISecuritySettings{}))
	assert.Equal(t, "token=[REDACTED]", sanitizeAndRedact("token=secret", model.AISecuritySettings{}))
}

func TestMCPDecodeArgumentsDefaultsToEmptyObject(t *testing.T) {
	var output struct {
		Value string `json:"value"`
	}
	require.NoError(t, decodeMCPArguments(nil, &output))
	assert.Empty(t, output.Value)
	assert.Error(t, decodeMCPArguments(json.RawMessage(`[]`), &output))
}

func newMCPDiscoveryFixture(t *testing.T) (*MCPService, *sql.DB) {
	t.Helper()
	db := testutil.NewTestDB(t)
	sessions := NewSessionService(db, newMockEventBus(), 30, t.TempDir(), nil, testutil.NewTestLogger())
	service := NewMCPService(db, newMCPTestKeychain(), sessions, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	return service, db
}

func encodeDecodeJSON(t *testing.T, input any, output any) {
	t.Helper()
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(encoded, output))
}

func mcpMustJSON(t *testing.T, input any) string {
	t.Helper()
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	return string(encoded)
}

func jsonNumber(value int64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestMCPDiscoveryDatabaseErrors(t *testing.T) {
	service, db := newMCPDiscoveryFixture(t)
	require.NoError(t, db.Close())
	assert.True(t, service.listSessionsTool(json.RawMessage(`{}`)).IsError)
	assert.True(t, service.listMacrosTool(json.RawMessage(`{}`)).IsError)
}

func TestMCPMacroExecutionReloadsFileContent(t *testing.T) {
	db := testutil.NewTestDB(t)
	macros := NewMacroService(db, nil, testutil.NewTestLogger())
	service := NewMCPService(db, newMCPTestKeychain(), nil, macros, newMockEventBus(), testutil.NewTestLogger())
	path := filepath.Join(t.TempDir(), "script.sh")
	require.NoError(t, os.WriteFile(path, []byte("echo one"), 0o600))
	macro, err := store.CreateMacro(db, model.Macro{Name: "script", FilePath: path})
	require.NoError(t, err)
	resolved, err := service.resolveToolCommand(mcpToolRunMacro, commandToolArguments{MacroID: macro.ID})
	require.NoError(t, err)
	assert.Equal(t, "echo one", resolved.command)
	require.NoError(t, os.WriteFile(path, []byte("echo two"), 0o600))
	verified, err := service.resolveToolCommand(mcpToolRunMacro, commandToolArguments{MacroID: macro.ID})
	require.NoError(t, err)
	assert.NotEqual(t, resolved.digest, verified.digest)
	_, err = service.verifyApprovedOperation(mcpToolRunMacro, commandToolArguments{MacroID: macro.ID}, resolved.digest)
	assert.ErrorContains(t, err, "changed before execution")
}

func TestMCPRunCommandNotFoundAndValidation(t *testing.T) {
	service, db := newMCPDiscoveryFixture(t)
	result := service.runCommandTool(t.Context(), mcpToolExec, json.RawMessage(`{"session_id":999,"command":"pwd"}`))
	assert.True(t, result.IsError)
	session, err := store.CreateSession(db, model.Session{Name: "s", Host: "127.0.0.1", Port: 22, Username: "root", AuthMethod: model.AuthPassword, KeepAlive: 30})
	require.NoError(t, err)
	result = service.runCommandTool(t.Context(), mcpToolExec, json.RawMessage(`{"session_id":`+jsonNumber(session.ID)+`,"command":" "}`))
	assert.True(t, result.IsError)
	result = service.runCommandTool(t.Context(), "unknown", json.RawMessage(`{}`))
	assert.True(t, result.IsError)
	assert.True(t, service.callTool(t.Context(), "not-found", json.RawMessage(`{}`)).IsError)
}

func TestMCPLoadExecutionConfigurationErrors(t *testing.T) {
	service, db := newMCPDiscoveryFixture(t)
	require.NoError(t, db.Close())
	_, _, err := service.loadExecutionConfiguration()
	assert.Error(t, err)
}

func TestMCPAuditAndWriteResultHelpers(t *testing.T) {
	service, _ := newMCPDiscoveryFixture(t)
	service.auditExecution(mcpToolExec, 3, model.MCPExecutionYolo, model.ExecutionRiskReadOnly, "success")
	assert.False(t, writeMCPResult("ok", nil).IsError)
	assert.True(t, writeMCPResult(nil, errors.New("failed")).IsError)
	assert.Equal(t, mcp.NewErrorResult("x", "y").IsError, true)
}
