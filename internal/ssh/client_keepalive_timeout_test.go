package ssh

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/ssh/testutil"
)

func TestKeepAliveRequestTimeoutDoesNotCloseConnection(t *testing.T) {
	address, _, stop := testutil.NewMockServerIgnoringGlobalRequests(t)
	t.Cleanup(stop)
	wrapper, err := Connect(context.Background(), model.Session{
		Host: "127.0.0.1", Port: mustParsePort(address), Username: "test", KeepAlive: 3600,
	}, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrapper.Close() })

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(2*time.Millisecond, 20*time.Millisecond, slog.Default())
	}()
	time.Sleep(50 * time.Millisecond)
	select {
	case <-wrapper.Done():
		t.Fatal("single keep-alive timeout closed a healthy SSH connection")
	default:
	}
}

func TestKeepAliveLateRequestErrorIsNotCountedTwice(t *testing.T) {
	wrapper := newClientWrapper(nil, nil)
	wrapper.activity = &transportActivity{}
	state := keepAliveLoopState{
		client: wrapper, requestTimeout: time.Hour, logger: slog.Default(),
		requestPending: true,
	}

	require.False(t, state.finishTimeout())
	require.Equal(t, 1, state.failures.consecutive)
	state.client.activity.recordInboundRead()
	require.False(t, state.finishTimeout())
	require.Zero(t, state.failures.consecutive)
	require.False(t, state.finishResult(errors.New("request failed after timeout")))
	assert.Zero(t, state.failures.consecutive)
}

func TestKeepAliveClosesAfterConsecutiveTimeouts(t *testing.T) {
	address, _, stop := testutil.NewMockServerIgnoringGlobalRequests(t)
	t.Cleanup(stop)
	wrapper, err := Connect(context.Background(), model.Session{
		Host: "127.0.0.1", Port: mustParsePort(address), Username: "test", KeepAlive: 3600,
	}, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrapper.Close() })

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(2*time.Millisecond, 5*time.Millisecond, slog.Default())
	}()

	select {
	case <-wrapper.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("SSH connection remained open after consecutive keep-alive timeouts")
	}
}

func TestKeepAliveReusesSingleRequestForConsecutiveTimeouts(t *testing.T) {
	connection := newBlockingKeepAliveConn()
	channels := make(chan gossh.NewChannel)
	requests := make(chan *gossh.Request)
	close(channels)
	close(requests)
	wrapper := newClientWrapper(gossh.NewClient(connection, channels, requests), nil)
	t.Cleanup(func() {
		connection.release()
		_ = wrapper.Close()
	})

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(5*time.Millisecond, 2*time.Millisecond, slog.Default())
	}()

	select {
	case <-wrapper.Done():
	case <-time.After(time.Second):
		t.Fatal("SSH connection did not close after three timed-out requests")
	}
	assert.Equal(t, 1, connection.callCount(),
		"a timed-out request must not be replaced while it is still pending")
}

func TestKeepAliveStreamingOutputPreventsFalseDisconnect(t *testing.T) {
	address, stop := testutil.NewOutputStreamingMockServer(t)
	t.Cleanup(stop)
	wrapper, err := Connect(context.Background(), model.Session{
		Host: "127.0.0.1", Port: mustParsePort(address), Username: "test", KeepAlive: 3600,
	}, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrapper.Close() })
	pty, err := OpenPTY(wrapper, "xterm-256color", 80, 24)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pty.Close() })
	received := make(chan []byte, 1)
	pty.SetReadCallback(func(data []byte) {
		select {
		case received <- data:
		default:
		}
	})

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(2*time.Millisecond, 4*time.Millisecond, slog.Default())
	}()
	select {
	case data := <-received:
		require.NotEmpty(t, data)
	case <-time.After(time.Second):
		t.Fatal("SSH output did not start")
	}
	assert.Never(t, func() bool {
		select {
		case <-wrapper.Done():
			return true
		default:
			return false
		}
	}, 100*time.Millisecond, 5*time.Millisecond,
		"continuous SSH output must keep the connection alive")
}

func TestKeepAliveSingleTimeoutDoesNotClose(t *testing.T) {
	connection := newBlockingKeepAliveConn()
	channels := make(chan gossh.NewChannel)
	requests := make(chan *gossh.Request)
	close(channels)
	close(requests)
	wrapper := newClientWrapper(gossh.NewClient(connection, channels, requests), nil)
	t.Cleanup(func() {
		connection.release()
		_ = wrapper.Close()
	})

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(time.Second, 20*time.Millisecond, slog.Default())
	}()
	<-connection.firstCall
	require.Eventually(t, func() bool { return connection.callCount() == 1 }, time.Second, time.Millisecond)

	time.Sleep(30 * time.Millisecond)
	select {
	case <-wrapper.Done():
		t.Fatal("one timed-out keepalive request closed the connection")
	default:
	}
	assert.Equal(t, 1, connection.callCount())
}

func TestKeepAliveTrafficPreventsFalseDisconnect(t *testing.T) {
	connection := newBlockingKeepAliveConn()
	channels := make(chan gossh.NewChannel)
	requests := make(chan *gossh.Request)
	close(channels)
	close(requests)
	wrapper := newClientWrapper(gossh.NewClient(connection, channels, requests), nil)
	wrapper.activity = &transportActivity{}
	t.Cleanup(func() {
		connection.release()
		_ = wrapper.Close()
	})

	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(5*time.Millisecond, 4*time.Millisecond, slog.Default())
	}()
	<-connection.firstCall

	for range 20 {
		time.Sleep(2 * time.Millisecond)
		wrapper.activity.recordInboundRead()
		select {
		case <-wrapper.Done():
			t.Fatal("inbound transport activity did not prevent keep-alive disconnect")
		default:
		}
	}
	assert.Equal(t, 1, connection.callCount())

	select {
	case <-wrapper.Done():
	case <-time.After(time.Second):
		t.Fatal("keep-alive did not close after transport activity stopped")
	}
}

type blockingKeepAliveConn struct {
	mu          sync.Mutex
	calls       int
	firstCall   chan struct{}
	firstOnce   sync.Once
	releaseCh   chan struct{}
	releaseOnce sync.Once
	closed      chan struct{}
	closeOnce   sync.Once
}

func newBlockingKeepAliveConn() *blockingKeepAliveConn {
	return &blockingKeepAliveConn{
		firstCall: make(chan struct{}),
		releaseCh: make(chan struct{}),
		closed:    make(chan struct{}),
	}
}

func (connection *blockingKeepAliveConn) SendRequest(string, bool, []byte) (bool, []byte, error) {
	connection.mu.Lock()
	connection.calls++
	connection.mu.Unlock()
	connection.firstOnce.Do(func() { close(connection.firstCall) })
	select {
	case <-connection.releaseCh:
		return true, nil, nil
	case <-connection.closed:
		return false, nil, errors.New("connection closed")
	}
}

func (connection *blockingKeepAliveConn) callCount() int {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	return connection.calls
}

func (connection *blockingKeepAliveConn) release() {
	connection.releaseOnce.Do(func() { close(connection.releaseCh) })
}

func (connection *blockingKeepAliveConn) OpenChannel(string, []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	return nil, nil, errors.New("not implemented")
}

func (connection *blockingKeepAliveConn) Close() error {
	connection.closeOnce.Do(func() { close(connection.closed) })
	return nil
}

func (connection *blockingKeepAliveConn) Wait() error {
	<-connection.closed
	return nil
}

func (connection *blockingKeepAliveConn) User() string { return "test" }

func (connection *blockingKeepAliveConn) SessionID() []byte { return nil }

func (connection *blockingKeepAliveConn) ClientVersion() []byte { return nil }

func (connection *blockingKeepAliveConn) ServerVersion() []byte { return nil }

func (connection *blockingKeepAliveConn) RemoteAddr() net.Addr { return keepAliveTestAddr("remote") }

func (connection *blockingKeepAliveConn) LocalAddr() net.Addr { return keepAliveTestAddr("local") }

func TestClientWrapperDoneClosesOnTransportLoss(t *testing.T) {
	address, disconnect, stop := testutil.NewMockServerIgnoringGlobalRequests(t)
	t.Cleanup(stop)
	wrapper, err := Connect(context.Background(), model.Session{
		Host: "127.0.0.1", Port: mustParsePort(address), Username: "test", KeepAlive: 3600,
	}, nil, testutil.KnownHostsPath(t), slog.Default())
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrapper.Close() })

	disconnect()

	select {
	case <-wrapper.Done():
	case <-time.After(time.Second):
		t.Fatal("SSH connection did not report transport loss")
	}
}
