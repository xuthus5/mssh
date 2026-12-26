package app

import "sync"

type wsEventPriority uint8

const (
	wsEventOutput wsEventPriority = iota
	wsEventControl
)

const (
	wsControlEventQueueSize  = 2048
	wsControlEventByteBudget = 4 << 20
	wsOutputEventQueueSize   = 1024
	wsOutputEventByteBudget  = 16 << 20
)

// wsEventBuffer keeps bulk terminal output separate from control events. Pushes
// never block the Wails event dispatcher; the writer drains control events first.
type wsEventBuffer struct {
	mu               sync.Mutex
	control          [][]byte
	controlBytes     int
	controlLimit     int
	controlByteLimit int
	output           [][]byte
	outputBytes      int
	outputLimit      int
	outputByteLimit  int
	notify           chan struct{}
	closed           bool
	overflowed       bool
}

func newWSEventBuffer() *wsEventBuffer {
	return &wsEventBuffer{
		controlLimit: wsControlEventQueueSize, controlByteLimit: wsControlEventByteBudget,
		outputLimit: wsOutputEventQueueSize, outputByteLimit: wsOutputEventByteBudget,
		notify: make(chan struct{}, 1),
	}
}

func (buffer *wsEventBuffer) push(payload []byte, priority wsEventPriority) bool {
	buffer.mu.Lock()
	if buffer.closed {
		buffer.mu.Unlock()
		return false
	}
	if priority == wsEventControl {
		if len(buffer.control) >= buffer.controlLimit || buffer.controlBytes+len(payload) > buffer.controlByteLimit {
			buffer.overflowed = true
			buffer.mu.Unlock()
			return false
		}
		buffer.control = append(buffer.control, payload)
		buffer.controlBytes += len(payload)
	} else {
		if len(buffer.output) >= buffer.outputLimit || buffer.outputBytes+len(payload) > buffer.outputByteLimit {
			buffer.overflowed = true
			buffer.mu.Unlock()
			return false
		}
		buffer.output = append(buffer.output, payload)
		buffer.outputBytes += len(payload)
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
		buffer.controlBytes -= len(payload)
		return payload, true
	}
	if len(buffer.output) > 0 {
		payload := buffer.output[0]
		buffer.output[0] = nil
		buffer.output = buffer.output[1:]
		buffer.outputBytes -= len(payload)
		return payload, true
	}
	return nil, false
}

func (buffer *wsEventBuffer) overflows() bool {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.overflowed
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
	buffer.controlBytes = 0
	buffer.output = nil
	buffer.outputBytes = 0
	buffer.mu.Unlock()
	buffer.signal()
}
