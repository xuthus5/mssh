package service

import (
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/service/testutil"
	"github.com/xuthus5/mssh/internal/store"
)

type mcpTestKeychain struct {
	data      map[string]map[string][]byte
	available bool
	getErr    error
	setErr    error
	deleteErr error
}

func newMCPTestKeychain() *mcpTestKeychain {
	return &mcpTestKeychain{data: make(map[string]map[string][]byte), available: true}
}

func (keychain *mcpTestKeychain) Get(service, account string) ([]byte, error) {
	if keychain.getErr != nil {
		return nil, keychain.getErr
	}
	return append([]byte(nil), keychain.data[service][account]...), nil
}

func (keychain *mcpTestKeychain) Set(service, account string, data []byte) error {
	if keychain.setErr != nil {
		return keychain.setErr
	}
	if keychain.data[service] == nil {
		keychain.data[service] = make(map[string][]byte)
	}
	keychain.data[service][account] = append([]byte(nil), data...)
	return nil
}

func (keychain *mcpTestKeychain) Delete(service, account string) error {
	if keychain.deleteErr != nil {
		return keychain.deleteErr
	}
	delete(keychain.data[service], account)
	return nil
}

func (keychain *mcpTestKeychain) IsAvailable() bool { return keychain.available }

func TestMCPServiceInitializesDefaultsAndToken(t *testing.T) {
	db := testutil.NewTestDB(t)
	keychain := newMCPTestKeychain()
	service := NewMCPService(db, keychain, nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)

	require.NoError(t, service.Initialize())
	status, err := service.GetStatus()
	require.NoError(t, err)
	assert.Equal(t, model.DefaultMCPServerPort, status.Port)
	assert.Equal(t, model.MCPExecutionReadWrite, status.ExecutionMode)
	assert.Equal(t, model.DefaultMCPCommandTimeoutSecs, status.CommandTimeoutSeconds)
	assert.Equal(t, model.DefaultMCPMaxOutputBytes, status.MaxOutputBytes)
	assert.False(t, status.AutoStart)
	assert.False(t, status.Running)
	assert.NotEmpty(t, status.Token)
	assert.Equal(t, []byte(status.Token), keychain.data[mcpKeychainService][mcpTokenAccount])
}

func TestMCPServiceMigrationUsesLegacyPortAndTokenEvenWithStoredConfig(t *testing.T) {
	db := testutil.NewTestDB(t)
	_, err := db.Exec(`INSERT INTO ai_settings (id, interaction_json, search_json, security_json) VALUES (1, '{"mcp":{"port":9911}}', '{}', '{}')`)
	require.NoError(t, err)
	keychain := newMCPTestKeychain()
	keychain.data[aiKeychainService] = map[string][]byte{legacyMCPTokenAccount: []byte("legacy-token")}
	require.NoError(t, store.SaveMCPServerSettings(db, model.DefaultMCPServerSettings()))
	service := NewMCPService(db, keychain, nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)

	require.NoError(t, service.Initialize())
	status, err := service.GetStatus()
	require.NoError(t, err)
	assert.Equal(t, model.DefaultMCPServerPort, status.Port)
	assert.Equal(t, "legacy-token", status.Token)
	assert.Empty(t, keychain.data[aiKeychainService][legacyMCPTokenAccount])
	assert.Equal(t, []byte("legacy-token"), keychain.data[mcpKeychainService][mcpTokenAccount])
}

func TestMCPServiceInitializesLegacyPort(t *testing.T) {
	db := testutil.NewTestDB(t)
	_, err := db.Exec(`INSERT INTO ai_settings (id, interaction_json, search_json, security_json) VALUES (1, '{"mcp":{"port":9911}}', '{}', '{}')`)
	require.NoError(t, err)
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	status, err := service.GetStatus()
	require.NoError(t, err)
	assert.Equal(t, 9911, status.Port)
}

func TestMCPServiceMigrationErrorsAreHandled(t *testing.T) {
	db := testutil.NewTestDB(t)
	keychain := newMCPTestKeychain()
	keychain.getErr = errors.New("read failed")
	service := NewMCPService(db, keychain, nil, nil, newMockEventBus(), testutil.NewTestLogger())
	assert.False(t, service.migrateLegacyToken())

	keychain.getErr = nil
	keychain.setErr = errors.New("write failed")
	keychain.data[aiKeychainService] = map[string][]byte{legacyMCPTokenAccount: []byte("legacy")}
	assert.False(t, service.migrateLegacyToken())

	keychain.setErr = nil
	keychain.deleteErr = errors.New("delete failed")
	assert.True(t, service.migrateLegacyToken())

	unavailable := &mcpTestKeychain{available: false}
	service.keychain = unavailable
	assert.False(t, service.migrateLegacyToken())
}

func TestMCPServiceSettingsValidationAndPortProtection(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())

	invalid := []model.MCPServerInput{
		{Port: 0, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 60, MaxOutputBytes: 1024},
		{Port: 8765, ExecutionMode: "bad", CommandTimeoutSeconds: 60, MaxOutputBytes: 1024},
		{Port: 8765, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 0, MaxOutputBytes: 1024},
		{Port: 8765, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 60, MaxOutputBytes: 10},
	}
	for _, input := range invalid {
		_, err := service.UpdateSettings(input)
		assert.Error(t, err)
	}

	port := reserveMCPPort(t)
	status, err := service.UpdateSettings(model.MCPServerInput{Port: port, ExecutionMode: model.MCPExecutionReadWriteAuto, CommandTimeoutSeconds: 30, MaxOutputBytes: 2048})
	require.NoError(t, err)
	assert.Equal(t, port, status.Port)
	started, err := service.Start()
	require.NoError(t, err)
	assert.True(t, started.Running)
	_, err = service.UpdateSettings(model.MCPServerInput{Port: port + 1, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 60, MaxOutputBytes: 64 * 1024})
	assert.ErrorContains(t, err, "stop the MCP server")
	config, err := service.GetServerConfig()
	require.NoError(t, err)
	assert.Empty(t, config.Token)
	require.NoError(t, service.Stop())
}

func TestMCPServicePortOccupiedFailsWithoutFallback(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	_, err = service.UpdateSettings(model.MCPServerInput{Port: port, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 60, MaxOutputBytes: 64 * 1024})
	require.NoError(t, err)
	_, err = service.Start()
	assert.ErrorContains(t, err, "listen on 127.0.0.1")
	status, statusErr := service.GetStatus()
	require.NoError(t, statusErr)
	assert.False(t, status.Running)
	assert.Equal(t, port, status.Port)
	assert.Contains(t, status.Error, "address already in use")
}

func TestMCPServiceTokenRotationAndStatus(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	before, err := service.GetStatus()
	require.NoError(t, err)
	after, err := service.RegenerateToken()
	require.NoError(t, err)
	assert.NotEqual(t, before.Token, after.Token)
	assert.NotEmpty(t, after.Token)
	assert.True(t, service.IsRunning() == false)
	assert.Empty(t, (*MCPService)(nil).ListPendingApprovals())
}

func TestMCPServiceAutoStartFailureIsRecorded(t *testing.T) {
	db := testutil.NewTestDB(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	settings := model.DefaultMCPServerSettings()
	settings.Port, settings.AutoStart = port, true
	require.NoError(t, store.SaveMCPServerSettings(db, settings))
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.initialize())
	status, err := service.GetStatus()
	require.NoError(t, err)
	assert.False(t, status.Running)
	assert.Contains(t, status.Error, "address already in use")
}

func TestMCPServiceRequiresInitializedDatabase(t *testing.T) {
	var service *MCPService
	_, err := service.GetStatus()
	assert.Error(t, err)
	assert.Error(t, service.Initialize())

	unavailable := &MCPService{}
	_, err = unavailable.GetStatus()
	assert.Error(t, err)
}

func TestMCPHTTPServerHelpersAndLifecycle(t *testing.T) {
	db := testutil.NewTestDB(t)
	service := NewMCPService(db, newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	port := reserveMCPPort(t)
	_, err := service.UpdateSettings(model.MCPServerInput{Port: port, ExecutionMode: model.MCPExecutionReadWrite, CommandTimeoutSeconds: 60, MaxOutputBytes: 64 * 1024})
	require.NoError(t, err)
	status, err := service.Start()
	require.NoError(t, err)
	assert.Equal(t, port, status.Port)
	assert.True(t, strings.HasPrefix(status.URL, "http://127.0.0.1:"))
	assert.True(t, strings.HasSuffix(status.URL, "/mcp"))

	server := service.server
	require.NotNil(t, server)
	server.setToken("rotated")
	assert.True(t, server.Authorized(testRequest("Bearer rotated")))
	assert.False(t, server.Authorized(testRequest("Bearer wrong")))
	assert.Equal(t, int64(mcpRequestLimitBytes), server.MaxRequestBytes())
	assert.Equal(t, "mssh", server.ServerInfo()["name"])
	assert.Contains(t, server.Instructions(), "mssh_list_sessions")
	assert.Len(t, server.Tools(), 4)
	assert.Equal(t, 0, (*mcpHTTPServer)(nil).port())
	assert.Empty(t, (*mcpHTTPServer)(nil).url())
	assert.NoError(t, (*mcpHTTPServer)(nil).stop())
}

func TestMCPServiceStorageErrors(t *testing.T) {
	service := NewMCPService(testutil.NewTestDB(t), newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	require.NoError(t, service.db.Close())
	_, err := service.GetStatus()
	assert.Error(t, err)
}

func TestMCPDefaultSettingsFilePermissionsConstants(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unused")
	assert.NotEmpty(t, dir)
	assert.Equal(t, model.DefaultMCPServerPort, 8765)
	assert.Equal(t, model.DefaultMCPApprovalWaitSeconds, 120)
}

func reserveMCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

func TestMCPHTTPServerStopWaitsForServeGoroutineAndIsIdempotent(t *testing.T) {
	service := NewMCPService(testutil.NewTestDB(t), newMCPTestKeychain(), nil, nil, newMockEventBus(), testutil.NewTestLogger())
	t.Cleanup(service.Shutdown)
	require.NoError(t, service.Initialize())
	settings := model.DefaultMCPServerSettings()
	settings.Port = reserveMCPPort(t)
	server, err := startMCPHTTPServer(service, settings, "secret", testutil.NewTestLogger())
	require.NoError(t, err)
	require.NotNil(t, server.done)

	require.NoError(t, server.stop())
	select {
	case <-server.done:
	default:
		t.Fatal("Serve goroutine still running after stop returned")
	}
	stoppedAt := server.done
	require.NoError(t, server.stop())
	assert.Equal(t, stoppedAt, server.done)

	partial := &mcpHTTPServer{}
	assert.NoError(t, partial.stop())
}
