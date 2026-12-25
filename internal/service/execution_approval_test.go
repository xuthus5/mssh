package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/pkg/event"
)

func TestExecutionApprovalCoordinatorApproveAndReject(t *testing.T) {
	bus := newMockEventBus()
	coordinator := NewExecutionApprovalCoordinator(bus, nil)
	coordinator.wait = time.Second
	approved, err := requestAndResolveApproval(t, coordinator, true)
	require.NoError(t, err)
	assert.True(t, approved)
	assert.Equal(t, event.ExecutionApprovalRequested, bus.Events()[0].Name)
	assert.Equal(t, event.ExecutionApprovalResolved, bus.Events()[1].Name)
	resolution := bus.Events()[1].Payload.(model.ExecutionApprovalResolution)
	assert.True(t, resolution.Approved)
	assert.Empty(t, resolution.Reason)

	approved, err = requestAndResolveApproval(t, coordinator, false)
	require.NoError(t, err)
	assert.False(t, approved)
	resolution = bus.Events()[3].Payload.(model.ExecutionApprovalResolution)
	assert.False(t, resolution.Approved)
	assert.Equal(t, "approval rejected", resolution.Reason)
}

func TestExecutionApprovalCoordinatorTimeoutAndLateResolution(t *testing.T) {
	bus := newMockEventBus()
	coordinator := NewExecutionApprovalCoordinator(bus, nil)
	coordinator.wait = 20 * time.Millisecond
	approved, err := coordinator.Request(t.Context(), model.ExecutionApprovalRequest{Source: model.ExecutionSourceMCP})
	assert.False(t, approved)
	assert.ErrorContains(t, err, "timed out")
	assert.Len(t, coordinator.ListPending(), 0)
	assert.Equal(t, event.ExecutionApprovalResolved, bus.Events()[1].Name)
	assert.Equal(t, "approval timed out", bus.Events()[1].Payload.(model.ExecutionApprovalResolution).Reason)
	assert.ErrorIs(t, coordinator.Resolve("missing", true), ErrApprovalNotFound)
}

func TestExecutionApprovalCoordinatorCancelAndRepeat(t *testing.T) {
	bus := newMockEventBus()
	coordinator := NewExecutionApprovalCoordinator(bus, nil)
	coordinator.wait = time.Second
	result := make(chan bool, 1)
	go func() {
		approved, _ := coordinator.Request(t.Context(), model.ExecutionApprovalRequest{Source: model.ExecutionSourceMCP})
		result <- approved
	}()
	waitForPendingApproval(t, coordinator)
	coordinator.CancelAll("stopped")
	assert.False(t, <-result)
	waitForEvents(t, bus, 2)
	assert.Equal(t, "stopped", bus.Events()[1].Payload.(model.ExecutionApprovalResolution).Reason)
}

func TestExecutionApprovalCoordinatorResolutionRaceIsSingleWinner(t *testing.T) {
	bus := newMockEventBus()
	coordinator := NewExecutionApprovalCoordinator(bus, nil)
	coordinator.wait = time.Second
	result := make(chan bool, 1)
	go func() {
		approved, _ := coordinator.Request(t.Context(), model.ExecutionApprovalRequest{Source: model.ExecutionSourceMCP})
		result <- approved
	}()
	waitForPendingApproval(t, coordinator)
	id := coordinator.ListPending()[0].ID
	require.NoError(t, coordinator.Resolve(id, true))
	assert.ErrorIs(t, coordinator.Resolve(id, false), ErrApprovalNotFound)
	assert.True(t, <-result)
	waitForEvents(t, bus, 2)
	assert.Equal(t, event.ExecutionApprovalResolved, bus.Events()[1].Name)
}

func TestExecutionApprovalCoordinatorContextCancellation(t *testing.T) {
	bus := newMockEventBus()
	coordinator := NewExecutionApprovalCoordinator(bus, nil)
	coordinator.wait = time.Second
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := coordinator.Request(ctx, model.ExecutionApprovalRequest{Source: model.ExecutionSourceMCP})
		result <- err
	}()
	waitForPendingApproval(t, coordinator)
	cancel()
	assert.ErrorIs(t, <-result, context.Canceled)
	waitForEvents(t, bus, 2)
	assert.Equal(t, context.Canceled.Error(), bus.Events()[1].Payload.(model.ExecutionApprovalResolution).Reason)
}

func TestExecutionApprovalCoordinatorNilSafety(t *testing.T) {
	var coordinator *ExecutionApprovalCoordinator
	_, err := coordinator.Request(t.Context(), model.ExecutionApprovalRequest{})
	assert.Error(t, err)
	assert.ErrorIs(t, coordinator.Resolve("id", true), ErrApprovalNotFound)
	assert.Empty(t, coordinator.ListPending())
	coordinator.CancelAll("none")
}

func requestAndResolveApproval(t *testing.T, coordinator *ExecutionApprovalCoordinator, approved bool) (bool, error) {
	t.Helper()
	result := make(chan bool, 1)
	errs := make(chan error, 1)
	go func() {
		value, err := coordinator.Request(t.Context(), model.ExecutionApprovalRequest{Source: model.ExecutionSourceMCP})
		result <- value
		errs <- err
	}()
	waitForPendingApproval(t, coordinator)
	require.NoError(t, coordinator.Resolve(coordinator.ListPending()[0].ID, approved))
	return <-result, <-errs
}

func waitForPendingApproval(t *testing.T, coordinator *ExecutionApprovalCoordinator) {
	t.Helper()
	require.Eventually(t, func() bool { return len(coordinator.ListPending()) == 1 }, time.Second, time.Millisecond)
}

func waitForEvents(t *testing.T, bus *mockEventBus, count int) {
	t.Helper()
	require.Eventually(t, func() bool { return len(bus.Events()) >= count }, time.Second, time.Millisecond)
}
