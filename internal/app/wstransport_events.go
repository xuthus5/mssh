package app

import "sync"

type wsEventPriority uint8

const (
	wsEventOutput wsEventPriority = iota
	wsEventControl
)

// wsEventBuffer keeps bulk terminal output separate from control events. Pushes
// never block the Wails event dispatcher; the writer drains control events first.
type wsEventBuffer struct {
	mu      sync.Mutex
	control [][]byte
	output  [][]byte
	notify  chan struct{}
	closed  bool
}

func newWSEventBuffer() *wsEventBuffer {
	return &wsEventBuffer{notify: make(chan struct{}, 1)}
}

func (buffer *wsEventBuffer) push(payload []byte, priority wsEventPriority) bool {
	buffer.mu.Lock()
	if buffer.closed {
		buffer.mu.Unlock()
		return false
	}
	if priority == wsEventControl {
		buffer.control = append(buffer.control, payload)
	} else {
		buffer.output = append(buffer.output, payload)
	}
	buffer.mu.Unlock()
	buffer.signal()
	return true
}

func (buffer *wsEventBuffer) pop() ([]byte, bool) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	if buffer.closed {
		return nil, false
	}
	if len(buffer.control) > 0 {
		payload := buffer.control[0]
		buffer.control[0] = nil
		buffer.control = buffer.control[1:]
		return payload, true
	}
	if len(buffer.output) > 0 {
		payload := buffer.output[0]
		buffer.output[0] = nil
		buffer.output = buffer.output[1:]
		return payload, true
	}
	return nil, false
}

func (buffer *wsEventBuffer) signal() {
	select {
	case buffer.notify <- struct{}{}:
	default:
	}
}

func (buffer *wsEventBuffer) close() {
	buffer.mu.Lock()
	if buffer.closed {
		buffer.mu.Unlock()
		return
	}
	buffer.closed = true
	buffer.control = nil
	buffer.output = nil
	buffer.mu.Unlock()
	buffer.signal()
}
