package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testMCPHandler struct {
	authorized bool
	maxBytes   int64
	result     CallResult
	lastName   string
	lastArgs   json.RawMessage
}

func (handler *testMCPHandler) Authorized(*http.Request) bool { return handler.authorized }

func (handler *testMCPHandler) MaxRequestBytes() int64 {
	if handler.maxBytes == 0 {
		return 1024
	}
	return handler.maxBytes
}

func (*testMCPHandler) ServerInfo() map[string]any {
	return map[string]any{"name": "test", "version": "1"}
}

func (*testMCPHandler) Instructions() string { return "instructions" }

func (*testMCPHandler) Tools() []Tool { return []Tool{{Name: "demo", Description: "demo"}} }

func (handler *testMCPHandler) CallTool(_ context.Context, name string, arguments json.RawMessage) CallResult {
	handler.lastName, handler.lastArgs = name, arguments
	return handler.result
}

func TestServeHTTPAuthorizationAndMethod(t *testing.T) {
	handler := &testMCPHandler{}
	recorder := httptest.NewRecorder()
	ServeHTTP(handler, recorder, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	assert.Equal(t, http.MethodPost, recorder.Header().Get("Allow"))

	recorder = httptest.NewRecorder()
	ServeHTTP(handler, recorder, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`)))
	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestServeHTTPValidRequests(t *testing.T) {
	handler := &testMCPHandler{authorized: true, result: NewTextResult(map[string]any{"ok": true}, false)}
	versions := []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25", "unsupported"}
	for _, version := range versions {
		response := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+version+`"}}`)
		result := response["result"].(map[string]any)
		expected := version
		if version == "unsupported" {
			expected = DefaultProtocolVersion
		}
		assert.Equal(t, expected, result["protocolVersion"])
		assert.Equal(t, "test", result["serverInfo"].(map[string]any)["name"])
		assert.Equal(t, "instructions", result["instructions"])
	}

	ping := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	assert.Empty(t, ping["result"].(map[string]any))
	list := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	assert.Equal(t, "demo", list["result"].(map[string]any)["tools"].([]any)[0].(map[string]any)["name"])
	call := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"demo","arguments":{"x":1}}}`)
	assert.Equal(t, "demo", handler.lastName)
	assert.JSONEq(t, `{"x":1}`, string(handler.lastArgs))
	assert.Nil(t, call["result"].(map[string]any)["isError"])
}

func TestServeHTTPNotificationsAndErrors(t *testing.T) {
	handler := &testMCPHandler{authorized: true}
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	recorder := httptest.NewRecorder()
	ServeHTTP(handler, recorder, request)
	assert.Equal(t, http.StatusAccepted, recorder.Code)
	assert.Empty(t, recorder.Body.Bytes())

	cases := []struct {
		name string
		body string
		code float64
	}{
		{"malformed", `{`, codeParseError},
		{"trailing", `{"jsonrpc":"2.0","id":1,"method":"ping"}{}`, codeInvalidRequest},
		{"extra parameter", `{"jsonrpc":"2.0","id":1,"method":"ping","extra":1}`, 0},
		{"bad envelope", `{"jsonrpc":"1.0","id":1,"method":"ping"}`, codeInvalidRequest},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"missing"}`, codeMethodNotFound},
		{"bad initialize params", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":[]}`, codeInvalidParams},
		{"bad tool params", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[]}`, codeInvalidParams},
		{"missing tool name", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`, codeInvalidParams},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			response := serveMCPJSON(t, handler, testCase.body)
			if testCase.code == 0 {
				assert.Contains(t, response, "result")
				return
			}
			assert.Equal(t, testCase.code, response["error"].(map[string]any)["code"])
		})
	}

	response := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"demo"}}`)
	assert.Nil(t, response["result"].(map[string]any)["isError"])
	assert.JSONEq(t, `{}`, string(handler.lastArgs))
}

func TestServeHTTPRequestSizeLimit(t *testing.T) {
	handler := &testMCPHandler{authorized: true, maxBytes: 8}
	response := serveMCPJSON(t, handler, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	assert.Equal(t, float64(codeParseError), response["error"].(map[string]any)["code"])
}

func TestMCPSupportHelpers(t *testing.T) {
	result := NewTextResult(map[string]any{"ok": true}, false)
	assert.False(t, result.IsError)
	assert.JSONEq(t, `{"ok":true}`, result.Content[0].Text)
	assert.Equal(t, map[string]any{"ok": true}, result.StructuredContent)

	failed := NewTextResult(make(chan int), false)
	assert.True(t, failed.IsError)
	assert.Contains(t, failed.Content[0].Text, "encode tool result failed")

	errorResult := NewErrorResult("bad", "failed")
	assert.True(t, errorResult.IsError)
	assert.Contains(t, errorResult.Content[0].Text, `"code":"bad"`)

	rpcError := &Error{Code: 42, Message: "boom"}
	assert.Equal(t, "boom", rpcError.Error())
	response := responseWithError(nil, rpcError)
	assert.Equal(t, 42, response.Error.Code)
	response = responseWithError(nil, errors.New("other"))
	assert.Equal(t, codeInvalidParams, response.Error.Code)

	for _, body := range []string{`{}`, `{} {}`} {
		decoder := json.NewDecoder(strings.NewReader(body))
		var value any
		assert.NoError(t, decoder.Decode(&value))
		if body == `{}` {
			assert.NoError(t, ensureEOF(decoder))
		} else {
			assert.Error(t, ensureEOF(decoder))
		}
	}
	invalid := json.NewDecoder(strings.NewReader(`{`))
	var value any
	assert.Error(t, invalid.Decode(&value))
	assert.Error(t, ensureEOF(invalid))
}

func TestWriteResponseHandlesEncodingError(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeResponse(recorder, Response{JSONRPC: "2.0", Result: make(chan int)})
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "write MCP response failed")
}

func serveMCPJSON(t *testing.T, handler Handler, body string) map[string]any {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer test")
	recorder := httptest.NewRecorder()
	ServeHTTP(handler, recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)
	raw, err := io.ReadAll(recorder.Result().Body)
	require.NoError(t, err)
	var response map[string]any
	require.NoError(t, json.Unmarshal(raw, &response))
	return response
}
