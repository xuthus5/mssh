package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/mcp"
	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/store"
)

type mcpRecordedCall struct {
	sessionID int64
	command   string
	timeout   time.Duration
	maxBytes  int
}

type mcpFakeExecutor struct {
	mu       sync.Mutex
	calls    []mcpRecordedCall
	result   model.MCPCommandResult
	err      error
	closeErr error
}

func (executor *mcpFakeExecutor) Execute(_ context.Context, sessionID int64, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error) {
	executor.mu.Lock()
	executor.calls = append(executor.calls, mcpRecordedCall{sessionID: sessionID, command: command, timeout: timeout, maxBytes: maxBytes})
	result, err := executor.result, executor.err
	executor.mu.Unlock()
	return result, err
}

func (executor *mcpFakeExecutor) Close() error { return executor.closeErr }

func (executor *mcpFakeExecutor) recorded() []mcpRecordedCall {
	executor.mu.Lock()
	defer executor.mu.Unlock()
	return append([]mcpRecordedCall(nil), executor.calls...)
}

func TestMCPCommandExecutionReadOnlyRedactsAndPreservesWhitespace(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	executor.result.Stdout = "  token=secret\n\t"
	executor.result.Stderr = "password=hunter2\n"
	result := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "pwd"))
	require.False(t, result.IsError)
	var commandResult model.MCPCommandResult
	encodeDecodeJSON(t, result.StructuredContent, &commandResult)
	assert.Equal(t, "  token=[REDACTED]\n\t", commandResult.Stdout)
	assert.Equal(t, "password=[REDACTED]\n", commandResult.Stderr)
	calls := executor.recorded()
	require.Len(t, calls, 1)
	assert.Equal(t, "pwd", calls[0].command)
	assert.Equal(t, time.Duration(model.DefaultMCPCommandTimeoutSecs)*time.Second, calls[0].timeout)
	assert.Equal(t, model.DefaultMCPMaxOutputBytes, calls[0].maxBytes)
}

func TestMCPCommandExecutionRequiresAndAcceptsApproval(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	results := make(chan mcp.CallResult, 1)
	go func() {
		results <- service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "touch /tmp/file"))
	}()
	pending := waitForMCPApproval(t, service)
	assert.Equal(t, model.ExecutionSourceMCP, pending.Source)
	assert.Equal(t, mcpToolExec, pending.Tool)
	assert.Equal(t, session.ID, pending.SessionID)
	assert.Equal(t, model.ExecutionRiskWrite, pending.RiskLevel)
	assert.NotEmpty(t, pending.OperationDigest)
	assert.NotEmpty(t, pending.ExpiresAt)
	require.NoError(t, service.ResolveApproval(pending.ID, true))
	result := <-results
	assert.False(t, result.IsError)
	require.Len(t, executor.recorded(), 1)
	assert.Equal(t, "touch /tmp/file", executor.recorded()[0].command)
}

func TestMCPCommandExecutionRejectsDeniedApproval(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	results := make(chan mcp.CallResult, 1)
	go func() {
		results <- service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "touch /tmp/file"))
	}()
	pending := waitForMCPApproval(t, service)
	require.NoError(t, service.ResolveApproval(pending.ID, false))
	result := <-results
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "rejected")
	assert.Empty(t, executor.recorded())
}

func TestMCPCommandExecutionApprovalTimeout(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	service.approvals.wait = 20 * time.Millisecond
	result := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "touch /tmp/file"))
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "timed out")
	assert.Empty(t, executor.recorded())
}

func TestMCPCommandExecutionReadOnlyModeAndYolo(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	require.NoError(t, setMCPExecutionMode(service, model.MCPExecutionReadOnly))
	denied := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "touch /tmp/file"))
	assert.True(t, denied.IsError)
	assert.Contains(t, denied.Content[0].Text, "read-only")
	assert.Empty(t, executor.recorded())

	require.NoError(t, setMCPExecutionMode(service, model.MCPExecutionYolo))
	allowed := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "rm -rf /"))
	assert.False(t, allowed.IsError)
	assert.Empty(t, service.ListPendingApprovals())
	assert.Len(t, executor.recorded(), 1)
}

func TestMCPCommandExecutionAutoMode(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	require.NoError(t, setMCPExecutionMode(service, model.MCPExecutionReadWriteAuto))
	allowed := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "touch /tmp/file"))
	assert.False(t, allowed.IsError)
	require.Len(t, executor.recorded(), 1)

	results := make(chan mcp.CallResult, 1)
	go func() {
		results <- service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "rm /tmp/file"))
	}()
	pending := waitForMCPApproval(t, service)
	assert.Equal(t, model.ExecutionRiskHigh, pending.RiskLevel)
	require.NoError(t, service.ResolveApproval(pending.ID, true))
	assert.False(t, (<-results).IsError)
}

func TestMCPMacroFileChangeAfterApprovalIsRejected(t *testing.T) {
	db := testutil.NewTestDB(t)
	macros := NewMacroService(db, nil, testutil.NewTestLogger())
	service := newInitializedMCPService(t, db, macros)
	session := createMCPSession(t, db)
	executor := &mcpFakeExecutor{}
	service.mu.Lock()
	service.executor = executor
	service.mu.Unlock()
	path := filepath.Join(t.TempDir(), "macro.sh")
	require.NoError(t, os.WriteFile(path, []byte("echo first"), 0o600))
	macro, err := store.CreateMacro(db, model.Macro{Name: "script", FilePath: path})
	require.NoError(t, err)
	args := json.RawMessage(`{"session_id":` + jsonNumber(session.ID) + `,"macro_id":` + jsonNumber(macro.ID) + `}`)
	results := make(chan mcp.CallResult, 1)
	go func() { results <- service.runCommandTool(t.Context(), mcpToolRunMacro, args) }()
	pending := waitForMCPApproval(t, service)
	assert.Contains(t, pending.Summary, "script")
	require.NoError(t, os.WriteFile(path, []byte("echo changed"), 0o600))
	require.NoError(t, service.ResolveApproval(pending.ID, true))
	result := <-results
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "changed before execution")
	assert.Empty(t, executor.recorded())
}

func TestMCPCommandExecutionHandlesBackendErrors(t *testing.T) {
	service, session, executor := newMCPExecutionFixture(t)
	executor.err = assert.AnError
	result := service.runCommandTool(t.Context(), mcpToolExec, execArgs(session.ID, "pwd"))
	assert.True(t, result.IsError)
	assert.Contains(t, result.Content[0].Text, "execution_failed")

	result = service.runCommandTool(t.Context(), mcpToolExec, json.RawMessage(`{"session_id":`+jsonNumber(session.ID)+`,"command":"pwd","timeout_seconds":999}`))
	assert.True(t, result.IsError)
	result = service.runCommandTool(t.Context(), mcpToolExec, json.RawMessage(`{"session_id":`+jsonNumber(session.ID)+`,"command":"pwd","bad":true}`))
	assert.True(t, result.IsError)
}

func TestMCPMacroResolutionErrors(t *testing.T) {
	service, session, _ := newMCPExecutionFixture(t)
	for _, raw := range []string{
		`{"session_id":` + jsonNumber(session.ID) + `,"macro_id":0}`,
		`{"session_id":` + jsonNumber(session.ID) + `,"macro_id":999}`,
		`{"session_id":` + jsonNumber(session.ID) + `,"macro_id":1}`,
	} {
		assert.True(t, service.runCommandTool(t.Context(), mcpToolRunMacro, json.RawMessage(raw)).IsError)
	}
}

func TestMCPHTTPHandlerProtocolAndAuthorization(t *testing.T) {
	service, _, _ := newMCPExecutionFixture(t)
	settings, _, err := store.LoadMCPServerSettings(service.db, model.DefaultMCPServerSettings())
	require.NoError(t, err)
	server, err := startMCPHTTPServer(service, settings, "secret", testutil.NewTestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.stop()) })
	server.setToken("secret2")
	endpoint := server.url()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`
	request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer secret2")
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "application/json", response.Header.Get("Content-Type"))
	var decoded map[string]any
	require.NoError(t, json.NewDecoder(response.Body).Decode(&decoded))
	assert.Contains(t, decoded, "result")

	request = httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	request.Header.Set("Authorization", "Bearer secret2")
	recorder := httptest.NewRecorder()
	server.serveHTTP(recorder, request)
	assert.Equal(t, http.StatusAccepted, recorder.Code)
	server.cancel()
	_, active := server.requestContext(context.Background())
	active()
}

func newMCPExecutionFixture(t *testing.T) (*MCPService, *model.Session, *mcpFakeExecutor) {
	t.Helper()
	db := testutil.NewTestDB(t)
	service := newInitializedMCPService(t, db, NewMacroService(db, nil, testutil.NewTestLogger()))
	session := createMCPSession(t, db)
	executor := &mcpFakeExecutor{}
	setMCPExecutor(t, service, executor)
	return service, session, executor
}

func newInitializedMCPService(t *testing.T, db *sql.DB, macros *MacroService) *MCPService {
	t.Helper()
	service := NewMCPService(db, newMCPTestKeychain(), nil, macros, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	return service
}

func createMCPSession(t *testing.T, db *sql.DB) *model.Session {
	t.Helper()
	session, err := store.CreateSession(db, model.Session{Name: "target", Host: "127.0.0.1", Port: 22, Username: "root", AuthMethod: model.AuthPassword, KeepAlive: 30})
	require.NoError(t, err)
	return session
}

func setMCPExecutor(t *testing.T, service *MCPService, executor mcpCommandExecutor) {
	t.Helper()
	service.mu.Lock()
	service.executor = executor
	service.mu.Unlock()
}

func setMCPExecutionMode(service *MCPService, mode model.MCPExecutionMode) error {
	settings := model.DefaultMCPServerSettings()
	settings.ExecutionMode = mode
	settings.Port = reserveMCPPortForSetting()
	return store.SaveMCPServerSettings(service.db, settings)
}

func reserveMCPPortForSetting() int {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return model.DefaultMCPServerPort
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}

func execArgs(sessionID int64, command string) json.RawMessage {
	encoded, _ := json.Marshal(map[string]any{"session_id": sessionID, "command": command})
	return encoded
}

func waitForMCPApproval(t *testing.T, service *MCPService) model.ExecutionApprovalRequest {
	t.Helper()
	var pending []model.ExecutionApprovalRequest
	require.Eventually(t, func() bool {
		pending = service.ListPendingApprovals()
		return len(pending) == 1
	}, time.Second, time.Millisecond)
	return pending[0]
}
