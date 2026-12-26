package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/xuthus5/mssh/internal/model"
)

type mcpHTTPServer struct {
	service  *MCPService
	settings model.MCPServerSettings
	http     *http.Server
	listener net.Listener
	mu       sync.RWMutex
	token    string
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	stopOnce sync.Once
	stopErr  error
}

const mcpServerShutdownTimeout = 2 * time.Second

func startMCPHTTPServer(service *MCPService, settings model.MCPServerSettings, token string, logger *slog.Logger) (*mcpHTTPServer, error) {
	address := fmt.Sprintf("127.0.0.1:%d", settings.Port)
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	server := &mcpHTTPServer{
		service: service, settings: settings, listener: listener, token: token, ctx: ctx, cancel: cancel, done: make(chan struct{}),
	}
	server.http = &http.Server{Handler: http.HandlerFunc(server.serveHTTP), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		defer close(server.done)
		if serveErr := server.http.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("MCP HTTP server failed", "error", serveErr)
			service.recordError(serveErr)
		}
	}()
	return server, nil
}

func (server *mcpHTTPServer) setToken(token string) {
	server.mu.Lock()
	server.token = token
	server.mu.Unlock()
}

func (server *mcpHTTPServer) port() int {
	if server == nil {
		return 0
	}
	if server.listener == nil {
		return server.settings.Port
	}
	if address, ok := server.listener.Addr().(*net.TCPAddr); ok {
		return address.Port
	}
	return server.settings.Port
}

func (server *mcpHTTPServer) url() string {
	if server == nil {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", server.port())
}

func (server *mcpHTTPServer) stop() error {
	if server == nil {
		return nil
	}
	server.stopOnce.Do(func() {
		if server.cancel != nil {
			server.cancel()
		}
		ctx, cancel := context.WithTimeout(context.Background(), mcpServerShutdownTimeout)
		defer cancel()
		var shutdownErr, closeErr error
		if server.http != nil {
			shutdownErr = server.http.Shutdown(ctx)
		}
		if server.listener != nil {
			closeErr = server.listener.Close()
		}
		if errors.Is(closeErr, net.ErrClosed) {
			closeErr = nil
		}
		if server.done != nil {
			<-server.done
		}
		server.stopErr = errors.Join(shutdownErr, closeErr)
	})
	return server.stopErr
}
