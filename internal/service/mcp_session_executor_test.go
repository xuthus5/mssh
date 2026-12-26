package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	"github.com/xuthus5/mssh/internal/model"
	sshclient "github.com/xuthus5/mssh/internal/ssh"
)

type fakeMCPOpener struct {
	mu            sync.Mutex
	session       model.Session
	knownHostPath string
	opens         int
	failOpen      bool
	dialDelay     time.Duration
}

func (opener *fakeMCPOpener) openAIAgentConnection(ctx context.Context, _ int64) (*sshclient.ClientWrapper, func(), error) {
	opener.mu.Lock()
	opener.opens++
	failOpen, delay := opener.failOpen, opener.dialDelay
	session, knownHostPath := opener.session, opener.knownHostPath
	opener.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	if failOpen {
		return nil, nil, errors.New("dial failed")
	}
	client, err := sshclient.Connect(ctx, session, nil, knownHostPath, slog.Default())
	if err != nil {
		return nil, nil, err
	}
	return client, func() {}, nil
}

func (opener *fakeMCPOpener) openCount() int {
	opener.mu.Lock()
	defer opener.mu.Unlock()
	return opener.opens
}

type fakeMCPServer struct {
	listener net.Listener
	config   *gossh.ServerConfig
	mu       sync.Mutex
	delay    time.Duration
	output   string
	exitCode uint32
	hang     bool
}

func startFakeMCPServer(t *testing.T) *fakeMCPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := gossh.NewSignerFromKey(privateKey)
	require.NoError(t, err)
	config := &gossh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	server := &fakeMCPServer{listener: listener, config: config, output: "remote output"}
	go server.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return server
}

func newFakeMCPOpener(t *testing.T, server *fakeMCPServer) *fakeMCPOpener {
	t.Helper()
	host, portText, err := net.SplitHostPort(server.listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	return &fakeMCPOpener{
		session:       model.Session{Name: "mcp-test", Host: host, Port: port, Username: "test", KeepAlive: 30},
		knownHostPath: filepath.Join(t.TempDir(), "known_hosts"),
	}
}

func (server *fakeMCPServer) serve() {
	for {
		connection, err := server.listener.Accept()
		if err != nil {
			return
		}
		go server.handleConnection(connection)
	}
}

func (server *fakeMCPServer) handleConnection(connection net.Conn) {
	sshConn, channels, requests, err := gossh.NewServerConn(connection, server.config)
	if err != nil {
		_ = connection.Close()
		return
	}
	defer func() { _ = sshConn.Close() }()
	go gossh.DiscardRequests(requests)
	for channelRequest := range channels {
		if channelRequest.ChannelType() != "session" {
			_ = channelRequest.Reject(gossh.UnknownChannelType, "unknown")
			continue
		}
		channel, channelRequests, acceptErr := channelRequest.Accept()
		if acceptErr != nil {
			continue
		}
		go server.handleSession(channel, channelRequests)
	}
}

func (server *fakeMCPServer) handleSession(channel gossh.Channel, requests <-chan *gossh.Request) {
	defer func() { _ = channel.Close() }()
	for request := range requests {
		if request.Type != "exec" {
			_ = request.Reply(false, nil)
			continue
		}
		_ = request.Reply(true, nil)
		server.mu.Lock()
		delay, output, exitCode, hang := server.delay, server.output, server.exitCode, server.hang
		server.mu.Unlock()
		if delay > 0 {
			time.Sleep(delay)
		}
		if output != "" {
			_, _ = io.WriteString(channel, output)
		}
		_, _ = channel.SendRequest("exit-status", false, gossh.Marshal(struct{ Status uint32 }{exitCode}))
		if !hang {
			return
		}
	}
}

func TestMCPSessionExecutorExecutesAndCachesConnection(t *testing.T) {
	server := startFakeMCPServer(t)
	opener := newFakeMCPOpener(t, server)
	executor := newMCPSessionExecutor(opener, slog.Default())
	t.Cleanup(func() { require.NoError(t, executor.Close()) })

	result, err := executor.Execute(context.Background(), 1, "echo ok", time.Second, 1024)
	require.NoError(t, err)
	assert.Equal(t, "remote output", result.Stdout)
	assert.Equal(t, 0, result.ExitCode)
	assert.False(t, result.Truncated)
	second, err := executor.Execute(context.Background(), 1, "echo again", time.Second, 1024)
	require.NoError(t, err)
	assert.Equal(t, 0, second.ExitCode)
	assert.Equal(t, 1, opener.openCount())
}

func TestMCPSessionExecutorReopensConnectionAfterPeerDisconnects(t *testing.T) {
	server := startFakeMCPServer(t)
	opener := newFakeMCPOpener(t, server)
	executor := newMCPSessionExecutor(opener, slog.Default())
	t.Cleanup(func() { require.NoError(t, executor.Close()) })

	_, err := executor.Execute(context.Background(), 1, "echo first", time.Second, 1024)
	require.NoError(t, err)
	connection, err := executor.connection(1)
	require.NoError(t, err)
	connection.mu.Lock()
	inactiveClient := connection.client
	connection.mu.Unlock()
	require.NoError(t, inactiveClient.Close())
	assert.Eventually(t, func() bool { return !mcpConnectionAlive(inactiveClient) }, time.Second, 5*time.Millisecond)

	_, err = executor.Execute(context.Background(), 1, "echo second", time.Second, 1024)
	require.NoError(t, err)
	assert.Equal(t, 2, opener.openCount())
}

func TestMCPSessionExecutorRejectsInvalidInputAndClosed(t *testing.T) {
	opener := &fakeMCPOpener{failOpen: true}
	executor := newMCPSessionExecutor(opener, slog.Default())
	_, err := executor.Execute(context.Background(), 0, "echo", time.Second, 1024)
	assert.ErrorContains(t, err, "invalid")
	_, err = executor.Execute(context.Background(), 1, "", time.Second, 1024)
	assert.ErrorContains(t, err, "invalid")

	blocked := newMCPSessionExecutor(opener, slog.Default())
	for range mcpMaxConcurrentCommands {
		blocked.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, blocked.acquire(ctx), context.Canceled)

	require.NoError(t, executor.Close())
	_, err = executor.Execute(context.Background(), 1, "echo", time.Second, 1024)
	assert.ErrorIs(t, err, errMCPServiceStopped)
}

func TestMCPSessionExecutorHandlesOpenFailureAndMissingOpener(t *testing.T) {
	opener := &fakeMCPOpener{failOpen: true}
	executor := newMCPSessionExecutor(opener, slog.Default())
	_, err := executor.Execute(context.Background(), 1, "echo", time.Second, 1024)
	assert.ErrorContains(t, err, "open MCP SSH connection")
	executor.mu.Lock()
	assert.Empty(t, executor.conns)
	executor.mu.Unlock()

	missing := newMCPSessionExecutor(nil, nil)
	_, err = missing.Execute(context.Background(), 1, "echo", time.Second, 1024)
	assert.ErrorContains(t, err, "unavailable")
}

func TestMCPSessionExecutorSerializesSameSessionAndRunsSessionsConcurrently(t *testing.T) {
	server := startFakeMCPServer(t)
	server.delay = 40 * time.Millisecond
	opener := newFakeMCPOpener(t, server)
	executor := newMCPSessionExecutor(opener, slog.Default())
	t.Cleanup(func() { require.NoError(t, executor.Close()) })

	runTwo := func(first, second int64) time.Duration {
		start := time.Now()
		var wg sync.WaitGroup
		for _, sessionID := range []int64{first, second} {
			wg.Add(1)
			go func(id int64) {
				_, executeErr := executor.Execute(context.Background(), sessionID, "echo", 2*time.Second, 1024)
				assert.NoError(t, executeErr)
				wg.Done()
			}(sessionID)
		}
		wg.Wait()
		return time.Since(start)
	}
	assert.GreaterOrEqual(t, runTwo(1, 1), 75*time.Millisecond)
	assert.Equal(t, 1, opener.openCount())
	server.delay = 30 * time.Millisecond
	assert.Less(t, runTwo(2, 3), 55*time.Millisecond)
	assert.Equal(t, 3, opener.openCount())
}

func TestMCPSessionExecutorTimeoutTruncationAndNonZeroExit(t *testing.T) {
	server := startFakeMCPServer(t)
	server.output = strings.Repeat("x", 4096)
	server.exitCode = 7
	opener := newFakeMCPOpener(t, server)
	executor := newMCPSessionExecutor(opener, slog.Default())
	t.Cleanup(func() { require.NoError(t, executor.Close()) })
	result, err := executor.Execute(context.Background(), 1, "echo large", time.Second, 128)
	require.NoError(t, err)
	assert.True(t, result.Truncated)
	assert.Len(t, result.Stdout, 128)
	assert.Equal(t, 7, result.ExitCode)

	server.mu.Lock()
	server.hang = true
	server.mu.Unlock()
	timedOut, err := executor.Execute(context.Background(), 2, "sleep", 20*time.Millisecond, 1024)
	require.NoError(t, err)
	assert.True(t, timedOut.TimedOut)
}

func TestMCPSessionExecutorHelpersAndOutputCollector(t *testing.T) {
	assert.False(t, mcpConnectionAlive(nil))
	assert.False(t, mcpConnectionAlive(&sshclient.ClientWrapper{}))
	assert.True(t, mcpConnectionAlive(&sshclient.ClientWrapper{Inner: &gossh.Client{}}))
	assert.Equal(t, 0, commandExitCode(nil))
	assert.Equal(t, mcpExitCodeUnavailable, commandExitCode(errors.New("boom")))
	assert.False(t, isCommandExit(errors.New("boom")))

	collector := newMCPOutputCollector(4)
	written, err := collector.writer(&collector.stdout).Write([]byte("abcdef"))
	require.NoError(t, err)
	assert.Equal(t, 6, written)
	assert.Equal(t, "abcd", collector.stdout.String())
	assert.True(t, collector.truncated)
}

func TestMCPSessionExecutorEvictsIdleConnectionAgainstCapacity(t *testing.T) {
	executor := newMCPSessionExecutor(nil, slog.Default())
	executor.maxConnections = 2
	executor.reaperInterval = 0
	now := time.Now()
	var mu sync.Mutex
	cleaned := make([]int64, 0)
	recordCleanup := func(id int64) func() {
		return func() {
			mu.Lock()
			cleaned = append(cleaned, id)
			mu.Unlock()
		}
	}
	executor.conns[1] = &mcpSessionConnection{lastUsed: now.Add(-2 * time.Minute), cleanup: recordCleanup(1)}
	executor.conns[2] = &mcpSessionConnection{lastUsed: now.Add(-time.Minute), cleanup: recordCleanup(2)}

	connection, err := executor.connection(3)
	require.NoError(t, err)
	require.NotNil(t, connection)
	mu.Lock()
	assert.Equal(t, []int64{1}, cleaned)
	mu.Unlock()
	assert.NotContains(t, executor.conns, int64(1))
	assert.Contains(t, executor.conns, int64(2))
	assert.Contains(t, executor.conns, int64(3))
	assert.Equal(t, 2, executor.maxConnections)

	executor.mu.Lock()
	executor.conns[1] = &mcpSessionConnection{lastUsed: now, cleanup: recordCleanup(1)}
	executor.conns[1].refs = 1
	executor.conns[2].refs = 1
	connection.refs = 1
	executor.mu.Unlock()
	_, err = executor.connection(4)
	assert.ErrorContains(t, err, "cache is full")
	require.NoError(t, executor.Close())
}

func TestMCPSessionExecutorPrunesIdleAndOverflowConnections(t *testing.T) {
	executor := newMCPSessionExecutor(nil, slog.Default())
	executor.maxConnections = 2
	executor.idleTTL = time.Minute
	executor.reaperInterval = 0
	now := time.Now()
	var mu sync.Mutex
	cleaned := make([]int64, 0)
	cleanup := func(id int64) func() {
		return func() {
			mu.Lock()
			cleaned = append(cleaned, id)
			mu.Unlock()
		}
	}
	executor.conns[1] = &mcpSessionConnection{lastUsed: now.Add(-2 * time.Minute), cleanup: cleanup(1)}
	executor.conns[2] = &mcpSessionConnection{lastUsed: now.Add(-2 * time.Minute), refs: 1, cleanup: cleanup(2)}
	executor.conns[3] = &mcpSessionConnection{lastUsed: now, cleanup: cleanup(3)}
	executor.maxConnections = 1

	executor.pruneIdleConnections(now)

	mu.Lock()
	assert.Equal(t, []int64{1, 3}, cleaned)
	mu.Unlock()
	assert.NotContains(t, executor.conns, int64(1))
	assert.Contains(t, executor.conns, int64(2))
	assert.NotContains(t, executor.conns, int64(3))
	require.NoError(t, executor.Close())
	executor.pruneIdleConnections(now)
	assert.NoError(t, executor.Close())
}

func TestMCPSessionExecutorReaperStopsOnClose(t *testing.T) {
	executor := newMCPSessionExecutor(nil, slog.Default())
	executor.idleTTL = 5 * time.Millisecond
	executor.reaperInterval = 5 * time.Millisecond
	connection, err := executor.connection(1)
	require.NoError(t, err)
	var cleanupCount sync.WaitGroup
	cleanupCount.Add(1)
	connection.mu.Lock()
	connection.cleanup = func() { cleanupCount.Done() }
	connection.mu.Unlock()
	executor.releaseConnection(1, connection, true)

	require.Eventually(t, func() bool {
		executor.mu.Lock()
		defer executor.mu.Unlock()
		return len(executor.conns) == 0
	}, time.Second, 10*time.Millisecond)
	cleanupCount.Wait()
	require.NoError(t, executor.Close())
	require.NoError(t, executor.Close())
}
