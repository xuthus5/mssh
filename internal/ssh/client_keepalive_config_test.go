package ssh

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestNormalizeKeepAliveInterval(t *testing.T) {
	tests := []struct {
		name     string
		interval time.Duration
		want     time.Duration
	}{
		{name: "unset uses default", interval: 0, want: defaultKeepAliveInterval},
		{name: "negative uses default", interval: -time.Second, want: defaultKeepAliveInterval},
		{name: "below minimum clamps", interval: time.Second, want: keepAliveMinInterval},
		{name: "minimum is preserved", interval: keepAliveMinInterval, want: keepAliveMinInterval},
		{name: "regular value is preserved", interval: 90 * time.Second, want: 90 * time.Second},
		{name: "above maximum clamps", interval: 25 * time.Hour, want: keepAliveMaxInterval},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, normalizeKeepAliveInterval(test.interval))
		})
	}
}

func TestKeepAliveUsesOpenSSHRequestAndAcceptsFailureReply(t *testing.T) {
	connection := &openSSHKeepAliveConn{}
	channels := make(chan gossh.NewChannel)
	requests := make(chan *gossh.Request)
	close(channels)
	close(requests)
	wrapper := newClientWrapper(gossh.NewClient(connection, channels, requests), nil)

	require.NoError(t, <-wrapper.beginKeepAliveRequest())
	assert.Equal(t, keepAliveRequestName, connection.lastRequestName())
}

type openSSHKeepAliveConn struct {
	mu          sync.Mutex
	requestName string
	closed      chan struct{}
	closeOnce   sync.Once
}

func (connection *openSSHKeepAliveConn) SendRequest(name string, _ bool, _ []byte) (bool, []byte, error) {
	connection.mu.Lock()
	connection.requestName = name
	connection.mu.Unlock()
	return false, nil, nil
}

func (connection *openSSHKeepAliveConn) OpenChannel(string, []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	return nil, nil, nil
}

func (connection *openSSHKeepAliveConn) Close() error {
	connection.closeOnce.Do(func() {
		if connection.closed != nil {
			close(connection.closed)
		}
	})
	return nil
}

func (connection *openSSHKeepAliveConn) Wait() error { return nil }

func (connection *openSSHKeepAliveConn) User() string { return "test" }

func (connection *openSSHKeepAliveConn) SessionID() []byte { return nil }

func (connection *openSSHKeepAliveConn) ClientVersion() []byte { return nil }

func (connection *openSSHKeepAliveConn) ServerVersion() []byte { return nil }

func (connection *openSSHKeepAliveConn) RemoteAddr() net.Addr { return keepAliveTestAddr("remote") }

func (connection *openSSHKeepAliveConn) LocalAddr() net.Addr { return keepAliveTestAddr("local") }

func (connection *openSSHKeepAliveConn) lastRequestName() string {
	connection.mu.Lock()
	defer connection.mu.Unlock()
	return connection.requestName
}
