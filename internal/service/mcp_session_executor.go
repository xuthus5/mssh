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
	mcpMaxCachedConnections  = 16
	mcpConnectionIdleTTL     = 5 * time.Minute
	mcpReaperInterval        = 30 * time.Second
)

type mcpConnectionOpener interface {
	openAIAgentConnection(ctx context.Context, sessionID int64) (*sshclient.ClientWrapper, func(), error)
}

type mcpCommandExecutor interface {
	Execute(ctx context.Context, sessionID int64, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error)
	Close() error
}

type mcpSessionExecutor struct {
	opener         mcpConnectionOpener
	logger         *slog.Logger
	mu             sync.Mutex
	conns          map[int64]*mcpSessionConnection
	slots          chan struct{}
	maxConnections int
	idleTTL        time.Duration
	reaperInterval time.Duration
	reaperStarted  bool
	closed         bool
	stop           chan struct{}
	stopOnce       sync.Once
	background     sync.WaitGroup
	closeOnce      sync.Once
	closeErr       error
}

func newMCPSessionExecutor(opener mcpConnectionOpener, logger *slog.Logger) *mcpSessionExecutor {
	if logger == nil {
		logger = slog.Default()
	}
	executor := &mcpSessionExecutor{
		opener: opener, logger: logger, conns: make(map[int64]*mcpSessionConnection),
		slots: make(chan struct{}, mcpMaxConcurrentCommands), maxConnections: mcpMaxCachedConnections,
		idleTTL: mcpConnectionIdleTTL, reaperInterval: mcpReaperInterval, stop: make(chan struct{}),
	}
	return executor
}

func (executor *mcpSessionExecutor) Execute(ctx context.Context, sessionID int64, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error) {
	if sessionID <= 0 || strings.TrimSpace(command) == "" || timeout <= 0 || maxBytes <= 0 {
		return model.MCPCommandResult{}, errors.New("invalid MCP command execution parameters")
	}
	executor.pruneIdleConnections(time.Now())
	connection, err := executor.connection(sessionID)
	if err != nil {
		return model.MCPCommandResult{}, err
	}
	connection.mu.Lock()
	result, resultErr := executor.executeConnection(ctx, sessionID, connection, command, timeout, maxBytes)
	keep := mcpConnectionAlive(connection.client)
	if !keep {
		executor.closeConnectionLocked(connection)
	}
	connection.mu.Unlock()
	executor.releaseConnection(sessionID, connection, keep)
	return result, resultErr
}

func (executor *mcpSessionExecutor) executeConnection(ctx context.Context, sessionID int64, connection *mcpSessionConnection, command string, timeout time.Duration, maxBytes int) (model.MCPCommandResult, error) {
	if executor.isClosed() {
		return model.MCPCommandResult{}, errMCPServiceStopped
	}
	if err := executor.acquire(ctx); err != nil {
		return model.MCPCommandResult{}, err
	}
	defer executor.release()
	if executor.isClosed() {
		return model.MCPCommandResult{}, errMCPServiceStopped
	}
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

func (executor *mcpSessionExecutor) Close() error {
	executor.closeOnce.Do(func() { executor.closeErr = executor.close() })
	return executor.closeErr
}

func (executor *mcpSessionExecutor) close() error {
	executor.mu.Lock()
	if executor.closed {
		executor.mu.Unlock()
		return nil
	}
	executor.closed = true
	connections := executor.conns
	executor.conns = make(map[int64]*mcpSessionConnection)
	executor.mu.Unlock()
	executor.stopOnce.Do(func() { close(executor.stop) })
	executor.background.Wait()
	var errs []error
	for _, connection := range connections {
		connection.mu.Lock()
		errs = append(errs, connection.cleanupConnection())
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
