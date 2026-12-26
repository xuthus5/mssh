package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	sshclient "github.com/xuthus5/mssh/internal/ssh"
)

type mcpSessionConnection struct {
	mu       sync.Mutex
	client   *sshclient.ClientWrapper
	cleanup  func()
	refs     int
	lastUsed time.Time
}

func (executor *mcpSessionExecutor) connection(sessionID int64) (*mcpSessionConnection, error) {
	executor.mu.Lock()
	if executor.closed {
		executor.mu.Unlock()
		return nil, errMCPServiceStopped
	}
	connection := executor.conns[sessionID]
	if connection != nil {
		connection.refs++
		connection.lastUsed = time.Now()
		executor.mu.Unlock()
		return connection, nil
	}
	var evicted *mcpSessionConnection
	if len(executor.conns) >= executor.maxConnections {
		evictedID, candidate := executor.evictionCandidateLocked()
		if candidate == nil {
			executor.mu.Unlock()
			return nil, fmt.Errorf("MCP connection cache is full (%d sessions)", executor.maxConnections)
		}
		delete(executor.conns, evictedID)
		evicted = candidate
	}
	connection = &mcpSessionConnection{refs: 1, lastUsed: time.Now()}
	executor.conns[sessionID] = connection
	executor.startReaperLocked()
	executor.mu.Unlock()
	if evicted != nil {
		evicted.mu.Lock()
		executor.logConnectionCloseError(evicted.cleanupConnection())
		evicted.mu.Unlock()
	}
	return connection, nil
}

func (executor *mcpSessionExecutor) evictionCandidateLocked() (int64, *mcpSessionConnection) {
	var candidateID int64
	var candidate *mcpSessionConnection
	for id, connection := range executor.conns {
		if connection.refs > 0 {
			continue
		}
		if candidate == nil || connection.lastUsed.Before(candidate.lastUsed) {
			candidateID, candidate = id, connection
		}
	}
	return candidateID, candidate
}

func (executor *mcpSessionExecutor) releaseConnection(sessionID int64, connection *mcpSessionConnection, keep bool) {
	var evicted *mcpSessionConnection
	executor.mu.Lock()
	if connection.refs > 0 {
		connection.refs--
	}
	connection.lastUsed = time.Now()
	if connection.refs == 0 && !keep {
		if current := executor.conns[sessionID]; current == connection {
			delete(executor.conns, sessionID)
		}
	}
	if !executor.closed && len(executor.conns) > executor.maxConnections {
		evictedID, candidate := executor.evictionCandidateLocked()
		if candidate != nil {
			evicted = candidate
			delete(executor.conns, evictedID)
		}
	}
	executor.mu.Unlock()
	if evicted != nil {
		evicted.mu.Lock()
		executor.logConnectionCloseError(evicted.cleanupConnection())
		evicted.mu.Unlock()
	}
}

func (executor *mcpSessionExecutor) ensureConnected(parent context.Context, sessionID int64, connection *mcpSessionConnection, timeout time.Duration) error {
	if mcpConnectionAlive(connection.client) {
		return nil
	}
	executor.closeConnectionLocked(connection)
	if executor.opener == nil {
		return errors.New("SSH session service is unavailable")
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	client, cleanup, err := executor.opener.openAIAgentConnection(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("open MCP SSH connection for session %d: %w", sessionID, err)
	}
	connection.client, connection.cleanup = client, cleanup
	return nil
}

func (executor *mcpSessionExecutor) startReaperLocked() {
	if executor.reaperStarted || executor.closed || executor.reaperInterval <= 0 {
		return
	}
	executor.reaperStarted = true
	executor.background.Add(1)
	go executor.reapIdleConnections()
}

func (executor *mcpSessionExecutor) reapIdleConnections() {
	defer executor.background.Done()
	ticker := time.NewTicker(executor.reaperInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			executor.pruneIdleConnections(time.Now())
		case <-executor.stop:
			return
		}
	}
}

func (executor *mcpSessionExecutor) pruneIdleConnections(now time.Time) {
	executor.mu.Lock()
	if executor.closed {
		executor.mu.Unlock()
		return
	}
	type expiredConnection struct {
		id         int64
		connection *mcpSessionConnection
	}
	expired := make([]expiredConnection, 0, len(executor.conns))
	for id, connection := range executor.conns {
		if connection.refs == 0 && now.Sub(connection.lastUsed) >= executor.idleTTL {
			expired = append(expired, expiredConnection{id: id, connection: connection})
			delete(executor.conns, id)
		}
	}
	for len(executor.conns) > executor.maxConnections {
		id, connection := executor.evictionCandidateLocked()
		if connection == nil {
			break
		}
		expired = append(expired, expiredConnection{id: id, connection: connection})
		delete(executor.conns, id)
	}
	executor.mu.Unlock()
	sort.Slice(expired, func(left, right int) bool {
		return expired[left].id < expired[right].id
	})
	for _, item := range expired {
		item.connection.mu.Lock()
		executor.logConnectionCloseError(item.connection.cleanupConnection())
		item.connection.mu.Unlock()
	}
}

func (executor *mcpSessionExecutor) closeConnectionLocked(connection *mcpSessionConnection) {
	executor.logConnectionCloseError(connection.cleanupConnection())
}

func (connection *mcpSessionConnection) cleanupConnection() error {
	var errs []error
	if connection.client != nil {
		if err := connection.client.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close MCP SSH connection: %w", err))
		}
	}
	if connection.cleanup != nil {
		connection.cleanup()
	}
	connection.client, connection.cleanup = nil, nil
	return errors.Join(errs...)
}

func (executor *mcpSessionExecutor) logConnectionCloseError(err error) {
	if err != nil && executor.logger != nil {
		executor.logger.Warn("close MCP SSH connection failed", "error", err)
	}
}
