package ssh

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	gossh "golang.org/x/crypto/ssh"
)

func TestKeepAliveSuccessResetsFailureCount(t *testing.T) {
	connection := newSequencedKeepAliveConn()
	channels := make(chan gossh.NewChannel)
	requests := make(chan *gossh.Request)
	close(channels)
	close(requests)
	wrapper := newClientWrapper(gossh.NewClient(connection, channels, requests), nil)
	wrapper.keepAliveWG.Add(1)
	go func() {
		defer wrapper.keepAliveWG.Done()
		wrapper.startKeepAliveWithTimeout(2*time.Millisecond, 5*time.Millisecond, nil)
	}()

	select {
	case <-wrapper.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("keep-alive did not close after three consecutive failures")
	}
	assert.Equal(t, keepAliveMaxFailures+2, connection.callCount(),
		"a successful request must reset the consecutive failure count")
}

type sequencedKeepAliveConn struct {
	mu        sync.Mutex
	calls     int
	closed    chan struct{}
	closeOnce sync.Once
}

func newSequencedKeepAliveConn() *sequencedKeepAliveConn {
	return &sequencedKeepAliveConn{closed: make(chan struct{})}
}

func (connection *sequencedKeepAliveConn) SendRequest(string, bool, []byte) (bool, []byte, error) {
	connection.mu.Lock()
	connection.calls++
	call := connection.calls
	connection.mu.Unlock()
	if call == 2 {
		return true, nil, nil
	}
	return false, nil, errors.New("request failed")
}

func (connection *sequencedKeepAliveConn) callCount() int {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	return connection.calls
}

func (connection *sequencedKeepAliveConn) OpenChannel(string, []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	return nil, nil, errors.New("not implemented")
}

func (connection *sequencedKeepAliveConn) Close() error {
	connection.closeOnce.Do(func() { close(connection.closed) })
	return nil
}

func (connection *sequencedKeepAliveConn) Wait() error {
	<-connection.closed
	return nil
}

func (connection *sequencedKeepAliveConn) User() string { return "test" }

func (connection *sequencedKeepAliveConn) SessionID() []byte { return nil }

func (connection *sequencedKeepAliveConn) ClientVersion() []byte { return nil }

func (connection *sequencedKeepAliveConn) ServerVersion() []byte { return nil }

func (connection *sequencedKeepAliveConn) RemoteAddr() net.Addr { return keepAliveTestAddr("remote") }

func (connection *sequencedKeepAliveConn) LocalAddr() net.Addr { return keepAliveTestAddr("local") }
