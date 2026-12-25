package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"github.com/xuthus5/mssh/internal/model"
	sshclient "github.com/xuthus5/mssh/internal/ssh"
)

const (
	mcpMaxConcurrentCommands = 8
	mcpExitCodeUnavailable   = -1
)

type mcpConnectionOpener interface {
	openAIAgentConnection(ctx context.Context, sessionID int64) (*sshclient.ClientWrapper, func(), error)
}

type mcpCommandExecutor interface {
	Execute(ctx context.Context, sessionID int64, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error)
	Close() error
}

type mcpSessionExecutor struct {
	opener mcpConnectionOpener
	logger *slog.Logger
	mu     sync.Mutex
	conns  map[int64]*mcpSessionConnection
	slots  chan struct{}
	closed bool
}

type mcpSessionConnection struct {
	mu      sync.Mutex
	client  *sshclient.ClientWrapper
	cleanup func()
}

func newMCPSessionExecutor(opener mcpConnectionOpener, logger *slog.Logger) *mcpSessionExecutor {
	if logger == nil {
		logger = slog.Default()
	}
	return &mcpSessionExecutor{
		opener: opener, logger: logger, conns: make(map[int64]*mcpSessionConnection),
		slots: make(chan struct{}, mcpMaxConcurrentCommands),
	}
}

func (executor *mcpSessionExecutor) Execute(ctx context.Context, sessionID int64, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error) {
	if sessionID <= 0 || strings.TrimSpace(command) == "" || timeout <= 0 || maxBytes <= 0 {
		return model.MCPCommandResult{}, errors.New("invalid MCP command execution parameters")
	}
	connection, err := executor.connection(sessionID)
	if err != nil {
		return model.MCPCommandResult{}, err
	}
	connection.mu.Lock()
	defer connection.mu.Unlock()
	if executor.isClosed() {
		return model.MCPCommandResult{}, errMCPServiceStopped
	}
	if err := executor.acquire(ctx); err != nil {
		return model.MCPCommandResult{}, err
	}
	defer executor.release()
	if err := executor.ensureConnected(ctx, sessionID, connection, timeout); err != nil {
		return model.MCPCommandResult{}, err
	}
	return executor.run(ctx, sessionID, connection, command, timeout, maxBytes)
}

func (executor *mcpSessionExecutor) acquire(ctx context.Context) error {
	select {
	case executor.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (executor *mcpSessionExecutor) release() {
	<-executor.slots
}

func (executor *mcpSessionExecutor) isClosed() bool {
	executor.mu.Lock()
	defer executor.mu.Unlock()
	return executor.closed
}

func (executor *mcpSessionExecutor) connection(sessionID int64) (*mcpSessionConnection, error) {
	executor.mu.Lock()
	defer executor.mu.Unlock()
	if executor.closed {
		return nil, errMCPServiceStopped
	}
	connection := executor.conns[sessionID]
	if connection == nil {
		connection = &mcpSessionConnection{}
		executor.conns[sessionID] = connection
	}
	return connection, nil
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

func (executor *mcpSessionExecutor) run(parent context.Context, sessionID int64, connection *mcpSessionConnection, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	remoteSession, err := connection.client.Inner.NewSession()
	if err != nil {
		executor.closeConnectionLocked(connection)
		return model.MCPCommandResult{}, fmt.Errorf("open MCP SSH command channel: %w", err)
	}
	output := newMCPOutputCollector(maxBytes)
	remoteSession.Stdout = output.writer(&output.stdout)
	remoteSession.Stderr = output.writer(&output.stderr)
	done := make(chan error, 1)
	go func() { done <- remoteSession.Run(command) }()
	var runErr error
	timedOut := false
	select {
	case runErr = <-done:
	case <-ctx.Done():
		timedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
		_ = remoteSession.Close()
		runErr = ctx.Err()
	}
	closeErr := remoteSession.Close()
	if !mcpConnectionAlive(connection.client) {
		executor.closeConnectionLocked(connection)
	}
	stdout, stderr, truncated := output.snapshot()
	result := model.MCPCommandResult{
		SessionID: sessionID, Stdout: stdout, Stderr: stderr, TimedOut: timedOut,
		ExitCode: commandExitCode(runErr), Truncated: truncated, DurationMS: time.Since(started).Milliseconds(),
	}
	if runErr == nil || timedOut || isCommandExit(runErr) {
		return result, nil
	}
	if closeErr != nil && !errors.Is(closeErr, io.EOF) {
		return result, errors.Join(fmt.Errorf("execute MCP command: %w", runErr), closeErr)
	}
	return result, fmt.Errorf("execute MCP command: %w", runErr)
}

func (executor *mcpSessionExecutor) closeConnectionLocked(connection *mcpSessionConnection) {
	if connection.client != nil {
		if err := connection.client.Close(); err != nil {
			executor.logger.Warn("close MCP SSH connection failed", "error", err)
		}
	}
	if connection.cleanup != nil {
		connection.cleanup()
	}
	connection.client, connection.cleanup = nil, nil
}

func (executor *mcpSessionExecutor) Close() error {
	executor.mu.Lock()
	executor.closed = true
	connections := executor.conns
	executor.conns = make(map[int64]*mcpSessionConnection)
	executor.mu.Unlock()
	var errs []error
	for _, connection := range connections {
		connection.mu.Lock()
		if connection.client != nil {
			if err := connection.client.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if connection.cleanup != nil {
			connection.cleanup()
		}
		connection.client, connection.cleanup = nil, nil
		connection.mu.Unlock()
	}
	return errors.Join(errs...)
}

func mcpConnectionAlive(client *sshclient.ClientWrapper) bool {
	if client == nil || client.Inner == nil {
		return false
	}
	done := client.Done()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return false
	default:
		return true
	}
}

func commandExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *gossh.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitStatus()
	}
	return mcpExitCodeUnavailable
}

func isCommandExit(err error) bool {
	var exitErr *gossh.ExitError
	return errors.As(err, &exitErr)
}

type mcpOutputCollector struct {
	mu        sync.Mutex
	remaining int
	stdout    bytes.Buffer
	stderr    bytes.Buffer
	truncated bool
}

type mcpOutputWriter struct {
	collector *mcpOutputCollector
	target    *bytes.Buffer
}

func newMCPOutputCollector(maxBytes int) *mcpOutputCollector {
	return &mcpOutputCollector{remaining: maxBytes}
}

func (collector *mcpOutputCollector) writer(target *bytes.Buffer) io.Writer {
	return &mcpOutputWriter{collector: collector, target: target}
}

func (collector *mcpOutputCollector) snapshot() (string, string, bool) {
	collector.mu.Lock()
	defer collector.mu.Unlock()
	return collector.stdout.String(), collector.stderr.String(), collector.truncated
}

func (writer *mcpOutputWriter) Write(content []byte) (int, error) {
	writer.collector.mu.Lock()
	defer writer.collector.mu.Unlock()
	originalLength := len(content)
	if len(content) > writer.collector.remaining {
		content = content[:writer.collector.remaining]
		writer.collector.truncated = true
	}
	if len(content) > 0 {
		if _, err := writer.target.Write(content); err != nil {
			return 0, err
		}
		writer.collector.remaining -= len(content)
	}
	return originalLength, nil
}

func sanitizeMCPOutput(value string) string {
	return strings.ToValidUTF8(value, "\uFFFD")
}
