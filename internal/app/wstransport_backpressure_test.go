package app

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	msshevent "github.com/xuthus5/mssh/pkg/event"
)

func TestWailsWSClientPrioritizesControlEventsOverOutput(t *testing.T) {
	client := newWailsWSClient(nil)
	require.True(t, client.enqueueOutputEvent([]byte("output")))
	require.True(t, client.enqueueControlEvent([]byte("session:state")))

	payload, ok := client.nextPayload(context.Background())
	require.True(t, ok)
	assert.Equal(t, []byte("session:state"), payload)
	payload, ok = client.nextPayload(context.Background())
	require.True(t, ok)
	assert.Equal(t, []byte("output"), payload)
}

func TestWailsWSClientPrioritizesRPCResponsesOverEvents(t *testing.T) {
	client := newWailsWSClient(nil)
	require.True(t, client.enqueueControlEvent([]byte("session:state")))
	require.True(t, client.enqueueRPC([]byte("rpc")))

	payload, ok := client.nextPayload(context.Background())
	require.True(t, ok)
	assert.Equal(t, []byte("rpc"), payload)
}

func TestWailsWSClientQueueEventAfterCloseFails(t *testing.T) {
	client := newWailsWSClient(nil)
	client.close()

	assert.False(t, client.enqueueControlEvent([]byte("control")))
	assert.False(t, client.enqueueOutputEvent([]byte("output")))
	assert.False(t, client.enqueueRPC([]byte("rpc")))
}

func TestWailsWSClientRPCPressureDropsResponseWithoutClosing(t *testing.T) {
	client := newWailsWSClient(nil)
	for range wsRPCQueueSize {
		require.True(t, client.enqueueRPC([]byte("queued")))
	}

	assert.False(t, client.enqueueRPC([]byte("dropped")))
	select {
	case <-client.done:
		t.Fatal("full RPC queue closed the IPC client")
	default:
	}

	<-client.writeCh
	require.True(t, client.enqueueRPC([]byte("after-drain")))
}

func TestWailsWSTransportDispatchesControlEventAheadOfOutput(t *testing.T) {
	client := newWailsWSClient(nil)
	transport := NewUnifiedIPCTransport(nil)
	transport.clients[nil] = client

	transport.DispatchWailsEvent(&application.CustomEvent{
		Name: msshevent.TerminalOutput,
		Data: msshevent.TerminalOutputPayload{TerminalID: "term-1", Sequence: 1, Data: []byte("x")},
	})
	transport.DispatchWailsEvent(&application.CustomEvent{
		Name: msshevent.ConnectionState,
		Data: map[string]any{"state": "disconnected"},
	})

	payload, ok := client.nextPayload(context.Background())
	require.True(t, ok)
	assert.Contains(t, string(payload), msshevent.ConnectionState)
	payload, ok = client.nextPayload(context.Background())
	require.True(t, ok)
	assert.Contains(t, string(payload), msshevent.TerminalOutput)
}

func TestWailsWSTransportEventPressureKeepsRPCAlive(t *testing.T) {
	transport, url := startTestWSTransport(t, func(context.Context, *application.RuntimeRequest) (any, error) {
		return "pong", nil
	})
	conn := dialWSTransport(t, url)
	waitClientCount(t, transport, 1)

	const eventCount = 512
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

func TestWSEventBufferEnforcesQueueAndByteBudgets(t *testing.T) {
	buffer := newWSEventBuffer()
	buffer.controlLimit = 2
	buffer.controlByteLimit = 6
	for _, payload := range [][]byte{[]byte("aa"), []byte("bb")} {
		require.True(t, buffer.push(payload, wsEventControl))
	}
	assert.False(t, buffer.push([]byte("cc"), wsEventControl))
	assert.True(t, buffer.overflows())

	buffer = newWSEventBuffer()
	buffer.controlLimit = 10
	buffer.controlByteLimit = 5
	require.True(t, buffer.push([]byte("abc"), wsEventControl))
	assert.False(t, buffer.push([]byte("def"), wsEventControl))

	buffer = newWSEventBuffer()
	buffer.outputLimit = 2
	for range 2 {
		require.True(t, buffer.push([]byte("out"), wsEventOutput))
	}
	assert.False(t, buffer.push([]byte("out"), wsEventOutput))
	payload, ok := buffer.pop()
	require.True(t, ok)
	assert.Equal(t, []byte("out"), payload)
	require.True(t, buffer.push([]byte("out"), wsEventOutput))

	buffer.close()
	payload, ok = buffer.pop()
	assert.False(t, ok)
	assert.Nil(t, payload)
}

func TestWailsWSClientClosesWhenEventQueueOverflows(t *testing.T) {
	client := newWailsWSClient(nil)
	client.events.mu.Lock()
	client.events.controlLimit = 1
	client.events.mu.Unlock()
	require.True(t, client.enqueueControlEvent([]byte("first")))
	assert.False(t, client.enqueueControlEvent([]byte("overflow")))
	select {
	case <-client.done:
	default:
		t.Fatal("event queue overflow did not close the client")
	}
	assert.False(t, client.enqueueControlEvent([]byte("after-close")))
}

func TestWailsWSTransportQueueOverflowDisconnectsSlowClient(t *testing.T) {
	transport, url := startTestWSTransport(t, func(context.Context, *application.RuntimeRequest) (any, error) {
		return "pong", nil
	})
	conn := dialWSTransport(t, url)
	waitClientCount(t, transport, 1)

	transport.mu.RLock()
	var client *wailsWSClient
	for _, current := range transport.clients {
		client = current
	}
	transport.mu.RUnlock()
	require.NotNil(t, client)
	client.events.mu.Lock()
	client.events.controlLimit = 0
	client.events.mu.Unlock()

	transport.DispatchWailsEvent(&application.CustomEvent{Name: "session:state", Data: map[string]any{"index": 0}})

	select {
	case <-client.done:
	case <-time.After(time.Second):
		t.Fatal("slow client was not closed after event queue overflow")
	}
	readCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _, readErr := conn.Read(readCtx)
	assert.Error(t, readErr)
	require.Eventually(t, func() bool { return transport.clientCount() == 0 }, 3*time.Second, 10*time.Millisecond)
}
