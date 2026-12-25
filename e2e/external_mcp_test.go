//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
)

type mcpClient struct {
	t     *testing.T
	url   string
	token string
	id    int
}

func (client *mcpClient) call(method string, params any) map[string]any {
	client.t.Helper()
	client.id++
	payload := map[string]any{"jsonrpc": "2.0", "id": client.id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	body, err := json.Marshal(payload)
	require.NoError(client.t, err)
	request, err := http.NewRequest(http.MethodPost, client.url, bytes.NewReader(body))
	require.NoError(client.t, err)
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(client.t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(client.t, http.StatusOK, response.StatusCode)
	var decoded map[string]any
	require.NoError(client.t, json.NewDecoder(response.Body).Decode(&decoded))
	return decoded
}

func (client *mcpClient) tool(name string, arguments map[string]any) map[string]any {
	client.t.Helper()
	return client.call("tools/call", map[string]any{"name": name, "arguments": arguments})
}

func (client *mcpClient) structured(name string, arguments map[string]any) any {
	client.t.Helper()
	response := client.tool(name, arguments)
	result, ok := response["result"].(map[string]any)
	require.True(client.t, ok, "missing tool result: %v", response)
	return result["structuredContent"]
}

func TestExternalMCPEndpointOperatesRemoteSession(t *testing.T) {
	fixture := startSSHD(t)
	appInstance, session := newFixtureSession(t, fixture)
	_, err := appInstance.MCP.UpdateSettings(model.MCPServerInput{
		Port: model.DefaultMCPServerPort, ExecutionMode: model.MCPExecutionYolo,
		CommandTimeoutSeconds: 30, MaxOutputBytes: 64 * 1024,
	})
	require.NoError(t, err)
	status, err := appInstance.MCP.Start()
	require.NoError(t, err)
	require.True(t, status.Running)
	require.NotEmpty(t, status.URL)
	require.NotEmpty(t, status.Token)
	t.Cleanup(func() { require.NoError(t, appInstance.MCP.Stop()) })

	client := &mcpClient{t: t, url: status.URL, token: status.Token}
	initialize := client.call("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "mssh-e2e", "version": "1"}})
	assert.NotNil(t, initialize["result"])
	tools := client.call("tools/list", nil)
	toolsJSON, err := json.Marshal(tools["result"])
	require.NoError(t, err)
	assert.Contains(t, string(toolsJSON), "mssh_list_sessions")
	assert.Contains(t, string(toolsJSON), "mssh_exec")

	sessions := client.structured("mssh_list_sessions", map[string]any{"query": session.Name})
	sessionsJSON, err := json.Marshal(sessions)
	require.NoError(t, err)
	assert.Contains(t, string(sessionsJSON), session.Name)
	exec := client.structured("mssh_exec", map[string]any{"session_id": session.ID, "command": "printf __MCP_E2E_OK__"})
	execJSON, err := json.Marshal(exec)
	require.NoError(t, err)
	assert.Contains(t, string(execJSON), "__MCP_E2E_OK__")
	macros := client.structured("mssh_list_macros", map[string]any{})
	assert.NotNil(t, macros)
}
