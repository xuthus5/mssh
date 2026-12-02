package app

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWailsWSClientEnqueueEventAppliesBackpressure(t *testing.T) {
	client := &wailsWSClient{
		eventCh: make(chan []byte, 1),
		done:    make(chan struct{}),
	}
	client.eventCh <- []byte("first")
	enqueued := make(chan bool, 1)
	go func() { enqueued <- client.enqueueEvent([]byte("second")) }()

	select {
	case <-enqueued:
		t.Fatal("event was dropped instead of applying backpressure")
	case <-client.done:
		t.Fatal("full event queue closed the IPC client")
	case <-time.After(20 * time.Millisecond):
	}

	assert.Equal(t, []byte("first"), <-client.eventCh)
	require.True(t, <-enqueued)
	assert.Equal(t, []byte("second"), <-client.eventCh)
}

func TestWailsWSClientEnqueueEventUnblocksWhenClosed(t *testing.T) {
	client := &wailsWSClient{
		eventCh: make(chan []byte, 1),
		done:    make(chan struct{}),
	}
	client.eventCh <- []byte("full")
	enqueued := make(chan bool, 1)
	go func() { enqueued <- client.enqueueEvent([]byte("blocked")) }()
	client.close()

	select {
	case accepted := <-enqueued:
		assert.False(t, accepted)
	case <-time.After(time.Second):
		t.Fatal("event enqueue did not unblock after client close")
	}
}

func TestWailsWSTransportEventPressureKeepsRPCAlive(t *testing.T) {
	transport, url := startTestWSTransport(t, func(context.Context, *application.RuntimeRequest) (any, error) {
		return "pong", nil
	})
	conn := dialWSTransport(t, url)
	waitClientCount(t, transport, 1)

	const eventCount = wsEventQueueSize * 2
	dispatched := make(chan struct{})
	go func() {
		defer close(dispatched)
		for index := range eventCount {
			transport.DispatchWailsEvent(&application.CustomEvent{
				Name: "session:state",
				Data: map[string]any{"index": index},
			})
		}
	}()

	for range eventCount {
		message := readWSMessage(t, conn)
		assert.Equal(t, "event", message["type"])
	}
	select {
	case <-dispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("event dispatch did not finish after the client drained the queue")
	}
	require.Equal(t, 1, transport.clientCount())

	require.NoError(t, conn.Write(context.Background(), websocket.MessageText, []byte(`{"id":"after-events","object":1,"method":2}`)))
	message := readWSMessage(t, conn)
	assert.Equal(t, "after-events", message["id"])
	assert.Equal(t, "pong", message["data"])
}
