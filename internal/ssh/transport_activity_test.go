package ssh

import (
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityTrackingConnCountsInboundReads(t *testing.T) {
	connection, peer := net.Pipe()
	t.Cleanup(func() {
		_ = connection.Close()
		_ = peer.Close()
	})
	tracked := newActivityTrackingConn(connection)
	writeDone := make(chan error, 1)
	go func() {
		_, err := peer.Write([]byte("x"))
		if err == nil {
			err = peer.Close()
		}
		writeDone <- err
	}()

	buffer := make([]byte, 1)
	read, err := tracked.Read(buffer)
	require.NoError(t, err)
	assert.Equal(t, 1, read)
	assert.Equal(t, uint64(1), tracked.activity.snapshot())

	read, err = tracked.Read(buffer)
	assert.Zero(t, read)
	assert.ErrorIs(t, err, io.EOF)
	assert.Equal(t, uint64(1), tracked.activity.snapshot())
	require.NoError(t, <-writeDone)
}

func TestTransportActivityAllowsNilReceiver(t *testing.T) {
	var activity *transportActivity

	assert.NotPanics(t, activity.recordInboundRead)
	assert.Zero(t, activity.snapshot())
	assert.False(t, activity.advancedSince(0))
}
