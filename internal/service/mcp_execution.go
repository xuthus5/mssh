package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/xuthus5/mssh/internal/mcp"
	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

type commandToolArguments struct {
	SessionID      int64  `json:"session_id"`
	Command        string `json:"command"`
	MacroID        int64  `json:"macro_id"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type resolvedMCPCommand struct {
	command string
	summary string
	digest  string
}

func (service *MCPService) runCommandTool(ctx context.Context, tool string, raw json.RawMessage) mcp.CallResult {
	var input commandToolArguments
	if err := decodeMCPArguments(raw, &input); err != nil {
		return mcp.NewErrorResult("invalid_arguments", err.Error())
	}
	if input.SessionID <= 0 {
		return mcp.NewErrorResult("invalid_arguments", "session_id must be a positive integer")
	}
	session, err := store.GetSession(service.db, input.SessionID)
	if err != nil || session == nil {
		return mcp.NewErrorResult("session_not_found", fmt.Sprintf("session %d was not found", input.SessionID))
	}
	resolved, err := service.resolveToolCommand(tool, input)
	if err != nil {
		return mcp.NewErrorResult("invalid_command", err.Error())
	}
	result, err := service.executeAuthorized(ctx, tool, *session, input, resolved)
	if err != nil {
		return mcp.NewErrorResult("execution_failed", err.Error())
	}
	return mcp.NewTextResult(result, false)
}

func (service *MCPService) resolveToolCommand(tool string, input commandToolArguments) (resolvedMCPCommand, error) {
	if tool == mcpToolExec {
		command := normalizeMacroCommand(input.Command)
		if err := validateMCPCommand(command); err != nil {
			return resolvedMCPCommand{}, err
		}
		return resolvedMCPCommand{command: command, summary: "MCP command execution", digest: commandDigest(command)}, nil
	}
	if input.MacroID <= 0 {
		return resolvedMCPCommand{}, fmt.Errorf("macro_id must be a positive integer")
	}
	if service.macros == nil {
		return resolvedMCPCommand{}, errors.New("macro service is unavailable")
	}
	macro, err := store.GetMacro(service.db, input.MacroID)
	if err != nil {
		return resolvedMCPCommand{}, fmt.Errorf("load macro: %w", err)
	}
	command, _, err := service.macros.resolveMacroCommand(macro)
	if err != nil {
		return resolvedMCPCommand{}, err
	}
	command = normalizeMacroCommand(command)
	if err := validateMCPCommand(command); err != nil {
		return resolvedMCPCommand{}, err
	}
	digest := commandDigest(fmt.Sprintf("%d\n%s\n%s", macro.ID, macro.FilePath, command))
	return resolvedMCPCommand{command: command, summary: "MCP macro execution: " + macro.Name, digest: digest}, nil
}

func (service *MCPService) executeAuthorized(ctx context.Context, tool string, session model.Session, input commandToolArguments, resolved resolvedMCPCommand) (model.MCPCommandResult, error) {
	settings, security, err := service.loadExecutionConfiguration()
	if err != nil {
		return model.MCPCommandResult{}, err
	}
	if err := validateMCPTimeout(input.TimeoutSeconds, settings.CommandTimeoutSeconds); err != nil {
		return model.MCPCommandResult{}, err
	}
	risk := classifyExecutionRisk(resolved.command, security.DenyPatterns)
	decision := newExecutionPolicy(settings.ExecutionMode).evaluate(risk)
	if decision.Decision == model.ExecutionDeny {
		service.auditExecution(tool, session.ID, settings.ExecutionMode, risk, "blocked")
		return model.MCPCommandResult{}, fmt.Errorf("execution denied: %s", decision.Reason)
	}
	if decision.Decision == model.ExecutionRequireApproval {
		if err := service.waitForApproval(ctx, tool, session, resolved, risk, security); err != nil {
			service.auditExecution(tool, session.ID, settings.ExecutionMode, risk, "denied")
			return model.MCPCommandResult{}, err
		}
		verified, verifyErr := service.verifyApprovedOperation(tool, input, resolved.digest)
		if verifyErr != nil {
			service.auditExecution(tool, session.ID, settings.ExecutionMode, risk, "blocked")
			return model.MCPCommandResult{}, verifyErr
		}
		resolved = verified
	}
	timeout := time.Duration(resolveMCPTimeout(settings.CommandTimeoutSeconds, input.TimeoutSeconds)) * time.Second
	result, err := service.commandExecutor().Execute(ctx, session.ID, resolved.command, timeout, settings.MaxOutputBytes)
	result.Stdout = sanitizeAndRedact(result.Stdout, security)
	result.Stderr = sanitizeAndRedact(result.Stderr, security)
	outcome := "success"
	if result.TimedOut {
		outcome = "timed_out"
	} else if err != nil {
		outcome = "failed"
	}
	service.auditExecution(tool, session.ID, settings.ExecutionMode, risk, outcome)
	return result, err
}

func (service *MCPService) commandExecutor() mcpCommandExecutor {
	service.mu.Lock()
	defer service.mu.Unlock()
	return service.executor
}

func (service *MCPService) loadExecutionConfiguration() (model.MCPServerSettings, model.AISecuritySettings, error) {
	settings, _, err := store.LoadMCPServerSettings(service.db, model.DefaultMCPServerSettings())
	if err != nil {
		return model.MCPServerSettings{}, model.AISecuritySettings{}, err
	}
	aiSettings, err := store.LoadAISettings(service.db, defaultAISettings())
	if err != nil {
		return model.MCPServerSettings{}, model.AISecuritySettings{}, err
	}
	return settings, aiSettings.Security, nil
}

func (service *MCPService) waitForApproval(ctx context.Context, tool string, session model.Session, resolved resolvedMCPCommand, risk model.ExecutionRiskLevel, security model.AISecuritySettings) error {
	approved, err := service.approvals.Request(ctx, model.ExecutionApprovalRequest{
		Source: model.ExecutionSourceMCP, RiskLevel: risk, Tool: tool, SessionID: session.ID, SessionName: session.Name,
		Summary: resolved.summary, CommandPreview: commandPreview(resolved.command, security.RedactionPatterns), OperationDigest: resolved.digest,
	})
	if err != nil {
		return fmt.Errorf("execution approval failed: %w", err)
	}
	if !approved {
		return errors.New("execution approval was rejected")
	}
	return nil
}

func (service *MCPService) verifyApprovedOperation(tool string, input commandToolArguments, digest string) (resolvedMCPCommand, error) {
	verified, err := service.resolveToolCommand(tool, input)
	if err != nil {
		return resolvedMCPCommand{}, fmt.Errorf("re-read approved operation: %w", err)
	}
	if verified.digest != digest {
		return resolvedMCPCommand{}, errors.New("approved operation changed before execution")
	}
	return verified, nil
}

func sanitizeAndRedact(value string, security model.AISecuritySettings) string {
	return redactAIText(sanitizeMCPOutput(value), security.RedactionPatterns)
}
