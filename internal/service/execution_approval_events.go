package service

import (
	"fmt"
	"time"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

func (s *AIService) buildAIExecutionApprovalRequest(taskID, stepID int64) model.ExecutionApprovalRequest {
	request := model.ExecutionApprovalRequest{
		ID: fmt.Sprintf("ai:%d:%d", taskID, stepID), Source: model.ExecutionSourceAI,
		Tool: "ai_agent", RiskLevel: model.ExecutionRiskCritical, CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(defaultExecutionApprovalWait),
	}
	step, err := store.GetAIAgentStep(s.db, stepID)
	if err != nil || step == nil {
		return request
	}
	request.Tool = step.ToolName
	request.RiskLevel = executionRiskForAI(step.Risk)
	request.Summary = fmt.Sprintf("AI Agent 请求执行 %s", step.ToolName)
	request.CommandPreview = commandPreview(step.ToolInput, nil)
	request.OperationDigest = commandDigest(step.ToolInput)
	if task, taskErr := store.GetAIAgentTask(s.db, taskID); taskErr == nil && task != nil {
		request.SessionID, request.SessionName = task.SessionID, task.SessionName
	}
	return request
}

func (s *AIService) emitExecutionApproval(name string, payload any) {
	if s.eventBus != nil {
		s.eventBus.Emit(name, payload)
	}
}
