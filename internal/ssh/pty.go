package ssh

import (
	"errors"
	"fmt"
	"io"
	"sync"

	gossh "golang.org/x/crypto/ssh"
)

const maxPendingRead = 1 << 20 // 1 MiB pre-callback buffer

type PTYSession struct {
	session      *gossh.Session
	stdin        io.WriteCloser
	stdout       io.Reader
	mu           sync.RWMutex
	readCb       func([]byte)
	pendingRead  []byte
	exitCb       func(error)
	exitErr      error
	exited       bool
	exitNotified bool
	closeOnce    sync.Once
	closeErr     error
	readWG       sync.WaitGroup
	startOnce    sync.Once
	closed       bool
}

func OpenPTY(c *ClientWrapper, termType string, cols, rows int) (*PTYSession, error) {
	pty, err := PreparePTY(c, termType, cols, rows)
	if err != nil {
		return nil, err
	}
	pty.Start()
	return pty, nil
}

func PreparePTY(c *ClientWrapper, termType string, cols, rows int) (*PTYSession, error) {
	session, err := c.Inner.NewSession()
	if err != nil {
		return nil, fmt.Errorf("new session: %w", err)
	}
	modes := gossh.TerminalModes{
		gossh.ECHO:          1,
		gossh.TTY_OP_ISPEED: 14400,
		gossh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty(termType, rows, cols, modes); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("request pty: %w", err)
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("start shell: %w", err)
	}
	return &PTYSession{session: session, stdin: stdin, stdout: stdout}, nil
}

func (p *PTYSession) Start() {
	p.startOnce.Do(func() {
		p.mu.Lock()
		if p.closed || p.stdout == nil {
			p.mu.Unlock()
			return
		}
		reader := p.stdout
		p.readWG.Add(1)
		p.mu.Unlock()
		go p.runReadLoop(reader)
	})
}

func (p *PTYSession) runReadLoop(reader io.Reader) {
	exitErr := p.waitExit(p.readOutput(reader))
	p.readWG.Done()
	p.notifyExit(exitErr)
}

func (p *PTYSession) readLoop(reader io.Reader) {
	p.notifyExit(p.waitExit(p.readOutput(reader)))
}

func (p *PTYSession) waitExit(readErr error) error {
	p.mu.RLock()
	session := p.session
	closed := p.closed
	p.mu.RUnlock()
	if session == nil || closed {
		return readErr
	}
	return normalizePTYExit(readErr, session.Wait())
}

func normalizePTYExit(readErr, waitErr error) error {
	if waitErr == nil {
		if readErr == nil || errors.Is(readErr, io.EOF) {
			return nil
		}
		return readErr
	}
	if readErr == nil || errors.Is(readErr, io.EOF) {
		return waitErr
	}
	return errors.Join(readErr, waitErr)
}

func (p *PTYSession) readOutput(reader io.Reader) error {
	buf := make([]byte, 4096)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			p.deliverRead(data)
		}
		if err != nil {
			return err
		}
	}
}

func (p *PTYSession) SetReadCallback(fn func([]byte)) {
	p.mu.Lock()
	p.readCb = fn
	pending := p.pendingRead
	p.pendingRead = nil
	p.mu.Unlock()
	if fn != nil && len(pending) > 0 {
		fn(pending)
	}
}

func (p *PTYSession) deliverRead(data []byte) {
	p.mu.Lock()
	callback := p.readCb
	if callback == nil {
		remaining := maxPendingRead - len(p.pendingRead)
		if remaining > 0 {
			if len(data) > remaining {
				data = data[:remaining]
			}
			p.pendingRead = append(p.pendingRead, data...)
		}
	}
	p.mu.Unlock()
	if callback != nil {
		callback(data)
	}
}

func (p *PTYSession) SetExitCallback(fn func(error)) {
	p.mu.Lock()
	p.exitCb = fn
	shouldNotify := p.exited && !p.exitNotified && fn != nil
	if shouldNotify {
		p.exitNotified = true
	}
	exitErr := p.exitErr
	p.mu.Unlock()
	if shouldNotify {
		fn(exitErr)
	}
}

func (p *PTYSession) notifyExit(err error) {
	p.mu.Lock()
	if p.exited {
		p.mu.Unlock()
		return
	}
	p.exited = true
	p.exitErr = err
	callback := p.exitCb
	if callback != nil {
		p.exitNotified = true
	}
	p.mu.Unlock()
	if callback != nil {
		callback(err)
	}
}

func (p *PTYSession) Write(data []byte) (int, error) {
	if p.stdin == nil {
		return 0, fmt.Errorf("stdin not available")
	}
	return p.stdin.Write(data)
}

func (p *PTYSession) Resize(cols, rows int) error {
	return p.session.WindowChange(rows, cols)
}

func (p *PTYSession) Close() error {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
		if p.session != nil {
			p.closeErr = p.session.Close()
		}
	})
	p.readWG.Wait()
	return p.closeErr
}
