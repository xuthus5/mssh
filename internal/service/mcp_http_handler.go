package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"

	"github.com/xuthus5/mssh/internal/mcp"
)

const (
	mcpServerVersion = "1.0.0"
	mcpServerName    = "mssh"
)

func (server *mcpHTTPServer) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := server.requestContext(request.Context())
	defer cancel()
	mcp.ServeHTTP(server, writer, request.WithContext(ctx))
}

func (server *mcpHTTPServer) requestContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(server.ctx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func (server *mcpHTTPServer) Authorized(request *http.Request) bool {
	server.mu.RLock()
	token := server.token
	server.mu.RUnlock()
	expected := "Bearer " + token
	actual := request.Header.Get("Authorization")
	return len(token) > 0 && subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) == 1
}

func (server *mcpHTTPServer) MaxRequestBytes() int64 {
	return mcpRequestLimitBytes
}

func (server *mcpHTTPServer) ServerInfo() map[string]any {
	return map[string]any{"name": mcpServerName, "version": mcpServerVersion}
}

func (server *mcpHTTPServer) Instructions() string {
	return "MSSH exposes managed SSH sessions. Call mssh_list_sessions first, then pass the returned session_id explicitly to mssh_exec or mssh_run_macro. Commands are non-interactive. A timed_out command must not be blindly retried because it may still have changed the remote system."
}

func (server *mcpHTTPServer) Tools() []mcp.Tool {
	return mcpTools()
}

func (server *mcpHTTPServer) CallTool(ctx context.Context, name string, arguments json.RawMessage) mcp.CallResult {
	finish, err := server.service.beginOperation()
	if err != nil {
		return mcp.NewErrorResult("service_unavailable", err.Error())
	}
	defer finish()
	return server.service.callTool(ctx, name, arguments)
}

func writeMCPResult(value any, err error) mcp.CallResult {
	if err != nil {
		return mcp.NewErrorResult("execution_error", err.Error())
	}
	return mcp.NewTextResult(value, false)
}
