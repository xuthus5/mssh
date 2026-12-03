package testutil

import (
	"crypto/rand"
	"crypto/rsa"
	"net"
	"path/filepath"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

// KnownHostsPath returns a writable known_hosts path under t.TempDir for tests.
func KnownHostsPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "known_hosts")
}

func NewMockServer(t *testing.T) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{})
}

func NewMockServerRejectPty(t *testing.T) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{rejectPty: true})
}

func NewMockServerRejectShell(t *testing.T) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{rejectShell: true})
}

func NewMockServerAutoLogout(t *testing.T) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{autoLogout: true})
}

func NewMockServerImmediateLogout(t *testing.T) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{autoLogout: true, immediateLogout: true})
}

func NewMockServerWithShellExit(t *testing.T, exitStatus uint32) (string, func()) {
	t.Helper()
	return newMockServerWithConfig(t, mockServerConfig{exitStatus: &exitStatus})
}

type mockServerConfig struct {
	rejectPty       bool
	rejectShell     bool
	autoLogout      bool
	immediateLogout bool
	exitStatus      *uint32
}

func newMockServerWithConfig(t *testing.T, cfg mockServerConfig) (string, func()) {
	t.Helper()
	config := &gossh.ServerConfig{
		NoClientAuth: true,
	}
	privateKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	signer, _ := gossh.NewSignerFromSigner(privateKey)
	config.AddHostKey(signer)
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				_, chans, reqs, _ := gossh.NewServerConn(conn, config)
				go gossh.DiscardRequests(reqs)
				for ch := range chans {
					if ch.ChannelType() == "session" {
						channel, requests, _ := ch.Accept()
						go func() {
							for req := range requests {
								switch req.Type {
								case "shell":
									if cfg.rejectShell {
										_ = req.Reply(false, nil)
									} else {
										_ = req.Reply(true, nil)
										_, _ = channel.Write([]byte("mock> "))
										if cfg.autoLogout {
											_, _ = channel.Write([]byte("time out waiting for input: auto-logout\r\n"))
											if !cfg.immediateLogout {
												time.Sleep(10 * time.Millisecond)
											}
											_ = channel.Close()
										}
										if cfg.exitStatus != nil {
											_, _ = channel.SendRequest("exit-status", false, gossh.Marshal(struct{ Status uint32 }{*cfg.exitStatus}))
											_ = channel.Close()
										}
									}
								case "pty-req":
									if cfg.rejectPty {
										_ = req.Reply(false, nil)
									} else {
										_ = req.Reply(true, nil)
									}
								default:
									_ = req.Reply(false, nil)
								}
							}
						}()
					}
				}
			}(conn)
		}
	}()
	return listener.Addr().String(), func() { _ = listener.Close() }
}
