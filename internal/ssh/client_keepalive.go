package ssh

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	keepAliveRequestName     = "keepalive@openssh.com"
	keepAliveRequestTimeout  = 10 * time.Second
	keepAliveMaxFailures     = 3
	keepAliveMinInterval     = 5 * time.Second
	keepAliveMaxInterval     = 24 * time.Hour
	defaultKeepAliveInterval = 60 * time.Second
)

var errKeepAliveTimedOut = errors.New("SSH keep-alive request timed out")

func (c *ClientWrapper) startManagedKeepAlive(interval time.Duration, logger *slog.Logger) {
	interval = normalizeKeepAliveInterval(interval)
	c.keepAliveWG.Add(1)
	go func() {
		defer c.keepAliveWG.Done()
		c.startKeepAlive(interval, logger)
	}()
}

func normalizeKeepAliveInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return defaultKeepAliveInterval
	}
	if interval < keepAliveMinInterval {
		return keepAliveMinInterval
	}
	if interval > keepAliveMaxInterval {
		return keepAliveMaxInterval
	}
	return interval
}

func (c *ClientWrapper) startKeepAlive(interval time.Duration, logger *slog.Logger) {
	c.startKeepAliveWithTimeout(interval, keepAliveRequestTimeout, logger)
}

func (c *ClientWrapper) startKeepAliveWithTimeout(interval, requestTimeout time.Duration, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	if interval <= 0 {
		interval = defaultKeepAliveInterval
	}
	if requestTimeout <= 0 {
		requestTimeout = keepAliveRequestTimeout
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	c.runKeepAliveLoop(ticker.C, requestTimeout, logger)
}

func (c *ClientWrapper) runKeepAliveLoop(ticks <-chan time.Time, requestTimeout time.Duration, logger *slog.Logger) {
	state := keepAliveLoopState{
		client: c, requestTimeout: requestTimeout, logger: logger,
		requestMarker: c.activity.snapshot(),
	}
	defer state.stopTimer()
	for {
		select {
		case <-ticks:
			state.startRequest()
		case err := <-state.result:
			if state.result == nil {
				continue
			}
			if state.finishResult(err) {
				return
			}
		case <-state.timeout:
			if state.finishTimeout() {
				return
			}
		case <-c.keepAliveDone():
			return
		}
	}
}

type keepAliveLoopState struct {
	client          *ClientWrapper
	requestTimeout  time.Duration
	logger          *slog.Logger
	failures        keepAliveFailureTracker
	requestMarker   uint64
	requestPending  bool
	requestTimedOut bool
	result          <-chan error
	timer           *time.Timer
	timeout         <-chan time.Time
}

func (state *keepAliveLoopState) startRequest() {
	if state.requestPending {
		return
	}
	if state.healthySince(state.requestMarker) {
		state.failures.reset()
		state.requestMarker = state.client.activity.snapshot()
		return
	}
	state.beginRequest()
}

func (state *keepAliveLoopState) beginRequest() {
	state.requestMarker = state.client.activity.snapshot()
	state.requestPending = true
	state.requestTimedOut = false
	state.result = state.client.beginKeepAliveRequest()
	state.resetTimer()
}

func (state *keepAliveLoopState) finishResult(err error) bool {
	state.stopTimer()
	hadTraffic := state.healthySince(state.requestMarker)
	timedOut := state.requestTimedOut
	state.requestMarker = state.client.activity.snapshot()
	state.requestPending = false
	state.requestTimedOut = false
	state.result = nil
	if err == nil || hadTraffic {
		state.failures.reset()
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	if timedOut {
		return false
	}
	return state.failures.recordFailure(state.client, state.logger, err)
}

func (state *keepAliveLoopState) finishTimeout() bool {
	state.stopTimer()
	if !state.requestPending {
		return false
	}
	if state.healthySince(state.requestMarker) {
		state.requestMarker = state.client.activity.snapshot()
		state.failures.reset()
		state.resetTimer()
		return false
	}
	state.requestTimedOut = true
	if state.failures.recordFailure(state.client, state.logger, errKeepAliveTimedOut) {
		return true
	}
	state.resetTimer()
	return false
}

func (state *keepAliveLoopState) healthySince(marker uint64) bool {
	return state.client.activity.advancedSince(marker)
}

func (state *keepAliveLoopState) resetTimer() {
	state.stopTimer()
	state.timer = time.NewTimer(state.requestTimeout)
	state.timeout = state.timer.C
}

func (state *keepAliveLoopState) stopTimer() {
	if state.timer == nil {
		return
	}
	state.timer.Stop()
	state.timer = nil
	state.timeout = nil
}

type keepAliveFailureTracker struct {
	consecutive int
}

func (tracker *keepAliveFailureTracker) reset() {
	tracker.consecutive = 0
}

func (tracker *keepAliveFailureTracker) recordFailure(c *ClientWrapper, logger *slog.Logger, err error) bool {
	tracker.consecutive++
	logger.Warn("keep-alive failed", "request", keepAliveRequestName, "error", err, "failCount", tracker.consecutive)
	if tracker.consecutive < keepAliveMaxFailures {
		return false
	}
	logger.Error("keep-alive connection is unhealthy, closing connection")
	_ = c.closeConnection()
	return true
}

func (c *ClientWrapper) beginKeepAliveRequest() <-chan error {
	result := make(chan error, 1)
	go func() {
		_, _, err := c.Inner.SendRequest(keepAliveRequestName, true, nil)
		result <- err
	}()
	return result
}

func (c *ClientWrapper) keepAliveDone() <-chan struct{} {
	if c == nil || c.keepAliveCtx == nil {
		return nil
	}
	return c.keepAliveCtx.Done()
}
