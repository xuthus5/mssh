package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

type aiAgentMCPServer struct {
	http     *http.Server
	listener net.Listener
	done     chan struct{}
	stopOnce sync.Once
	stopErr  error
}

func startAIAgentMCPServer(bridge *aiAgentMCPBridge) (*aiAgentMCPServer, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for AI agent MCP: %w", err)
	}
	httpServer := &http.Server{Handler: http.HandlerFunc(bridge.serveHTTP), ReadHeaderTimeout: 5 * time.Second}
	server := &aiAgentMCPServer{http: httpServer, listener: listener, done: make(chan struct{})}
	go func() {
		defer close(server.done)
		if serveErr := httpServer.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			if bridge.service != nil && bridge.service.logger != nil {
				bridge.service.logger.Error("AI agent MCP server failed", "taskID", bridge.task.ID, "error", serveErr)
			}
		}
	}()
	return server, nil
}

func (server *aiAgentMCPServer) url() string {
	return "http://" + server.listener.Addr().String() + "/mcp"
}

func (server *aiAgentMCPServer) stop() error {
	if server == nil {
		return nil
	}
	server.stopOnce.Do(func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		var shutdownErr, closeErr error
		if server.http != nil {
			shutdownErr = server.http.Shutdown(shutdownCtx)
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
