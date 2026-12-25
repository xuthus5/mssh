package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/pkg/event"
)

const defaultExecutionApprovalWait = model.DefaultMCPApprovalWaitSeconds * time.Second

var ErrApprovalNotFound = errors.New("approval request not found")

type pendingExecutionApproval struct {
	request  model.ExecutionApprovalRequest
	decision chan approvalDecision
}

type approvalDecision struct {
	approved bool
	reason   string
}

type ExecutionApprovalCoordinator struct {
	mu       sync.Mutex
	pending  map[string]pendingExecutionApproval
	eventBus EventBus
	logger   *slog.Logger
	wait     time.Duration
}

func NewExecutionApprovalCoordinator(eventBus EventBus, logger *slog.Logger) *ExecutionApprovalCoordinator {
	if logger == nil {
		logger = slog.Default()
	}
	return &ExecutionApprovalCoordinator{
		pending: make(map[string]pendingExecutionApproval), eventBus: eventBus, logger: logger, wait: defaultExecutionApprovalWait,
	}
}

func (coordinator *ExecutionApprovalCoordinator) Request(ctx context.Context, request model.ExecutionApprovalRequest) (bool, error) {
	if coordinator == nil {
		return false, errors.New("execution approval coordinator is unavailable")
	}
	createdAt := time.Now().UTC()
	request.ID, request.CreatedAt, request.ExpiresAt = newApprovalID(), createdAt, createdAt.Add(coordinator.wait)
	decision := make(chan approvalDecision, 1)
	coordinator.mu.Lock()
	coordinator.pending[request.ID] = pendingExecutionApproval{request: request, decision: decision}
	coordinator.mu.Unlock()
	coordinator.emit(event.ExecutionApprovalRequested, request)
	defer coordinator.remove(request.ID)
	timer := time.NewTimer(coordinator.wait)
	defer timer.Stop()
	select {
	case resolved := <-decision:
		coordinator.emit(event.ExecutionApprovalResolved, model.ExecutionApprovalResolution{ID: request.ID, Approved: resolved.approved, Reason: resolved.reason, CreatedAt: time.Now().UTC()})
		return resolved.approved, nil
	case <-timer.C:
		if !coordinator.claim(request.ID) {
			resolved := <-decision
			coordinator.emit(event.ExecutionApprovalResolved, model.ExecutionApprovalResolution{ID: request.ID, Approved: resolved.approved, Reason: resolved.reason, CreatedAt: time.Now().UTC()})
			return resolved.approved, nil
		}
		coordinator.emit(event.ExecutionApprovalResolved, model.ExecutionApprovalResolution{ID: request.ID, Approved: false, Reason: "approval timed out", CreatedAt: time.Now().UTC()})
		return false, fmt.Errorf("approval request %s timed out", request.ID)
	case <-ctx.Done():
		if !coordinator.claim(request.ID) {
			resolved := <-decision
			coordinator.emit(event.ExecutionApprovalResolved, model.ExecutionApprovalResolution{ID: request.ID, Approved: resolved.approved, Reason: resolved.reason, CreatedAt: time.Now().UTC()})
			return resolved.approved, nil
		}
		coordinator.emit(event.ExecutionApprovalResolved, model.ExecutionApprovalResolution{ID: request.ID, Approved: false, Reason: ctx.Err().Error(), CreatedAt: time.Now().UTC()})
		return false, ctx.Err()
	}
}

func (coordinator *ExecutionApprovalCoordinator) Resolve(id string, approved bool) error {
	if coordinator == nil || id == "" {
		return ErrApprovalNotFound
	}
	coordinator.mu.Lock()
	pending, exists := coordinator.pending[id]
	if exists {
		select {
		case pending.decision <- approvalDecision{approved: approved, reason: resolutionReason(approved)}:
			delete(coordinator.pending, id)
		default:
			delete(coordinator.pending, id)
			coordinator.mu.Unlock()
			return ErrApprovalNotFound
		}
	}
	coordinator.mu.Unlock()
	if !exists {
		return ErrApprovalNotFound
	}
	return nil
}

func (coordinator *ExecutionApprovalCoordinator) ListPending() []model.ExecutionApprovalRequest {
	if coordinator == nil {
		return []model.ExecutionApprovalRequest{}
	}
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	requests := make([]model.ExecutionApprovalRequest, 0, len(coordinator.pending))
	for _, pending := range coordinator.pending {
		requests = append(requests, pending.request)
	}
	return requests
}

func (coordinator *ExecutionApprovalCoordinator) CancelAll(reason string) {
	if coordinator == nil {
		return
	}
	coordinator.mu.Lock()
	pending := make([]pendingExecutionApproval, 0, len(coordinator.pending))
	for id, item := range coordinator.pending {
		pending = append(pending, item)
		delete(coordinator.pending, id)
	}
	coordinator.mu.Unlock()
	for _, item := range pending {
		select {
		case item.decision <- approvalDecision{reason: reason}:
		default:
		}
	}
}

func (coordinator *ExecutionApprovalCoordinator) claim(id string) bool {
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if _, exists := coordinator.pending[id]; !exists {
		return false
	}
	delete(coordinator.pending, id)
	return true
}

func resolutionReason(approved bool) string {
	if approved {
		return ""
	}
	return "approval rejected"
}

func (coordinator *ExecutionApprovalCoordinator) remove(id string) {
	coordinator.mu.Lock()
	delete(coordinator.pending, id)
	coordinator.mu.Unlock()
}

func (coordinator *ExecutionApprovalCoordinator) emit(name string, payload any) {
	if coordinator.eventBus != nil {
		coordinator.eventBus.Emit(name, payload)
	}
}

func newApprovalID() string {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return fmt.Sprintf("approval-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(value)
}
