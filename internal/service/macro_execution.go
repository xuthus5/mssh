package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

func (m *MacroService) Execute(terminalID, command string) error {
	operationContext, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	return m.executeCommand(operationContext, terminalID, command, "宏执行")
}

func (m *MacroService) ExecuteByID(terminalID string, macroID int64) error {
	operationContext, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	if macroID <= 0 {
		return fmt.Errorf("invalid macro id")
	}
	macro, err := store.GetMacro(m.db, macroID)
	if err != nil {
		return fmt.Errorf("load macro: %w", err)
	}
	command, summary, err := m.resolveMacroCommand(macro)
	if err != nil {
		return err
	}
	return m.executeCommand(operationContext, terminalID, command, summary)
}

func (m *MacroService) resolveMacroCommand(macro *model.Macro) (string, string, error) {
	if strings.TrimSpace(macro.FilePath) == "" {
		return macro.Command, "宏执行", nil
	}
	path, err := validateLocalFilePath(macro.FilePath)
	if err != nil {
		return "", "", fmt.Errorf("invalid macro file path: %w", err)
	}
	content, err := readBoundedRegularFile(path, "macro file", maxMacroCommandBytes)
	if err != nil {
		return "", "", fmt.Errorf("read macro file: %w", err)
	}
	return string(content), "宏文件执行", nil
}

func (m *MacroService) executeCommand(operationContext context.Context, terminalID, command, summary string) error {
	if strings.TrimSpace(terminalID) == "" {
		return fmt.Errorf("invalid terminal id")
	}
	command = normalizeMacroCommand(command)
	if err := validateMacroCommand(command, true); err != nil {
		return err
	}
	security := m.loadMacroSecuritySettings()
	if blocked := macroCommandBlocked(command, security); blocked != "" {
		recordAudit(m.db, m.logger, model.AuditEvent{
			Action: "macro_execute", TargetType: "terminal", TargetID: terminalID,
			Summary: "宏执行被策略阻断", Outcome: "blocked",
		})
		return fmt.Errorf("macro blocked: %s", blocked)
	}
	m.logger.Info("executing macro", "terminalID", terminalID)
	if m.terminals == nil {
		return fmt.Errorf("execute macro: no terminal service available")
	}
	timeout := macroCommandTimeout(security)
	err := writeTerminalWithContext(operationContext, m.terminals, terminalID, macroCommandWithEnter(command), timeout)
	outcome := "success"
	if err != nil {
		outcome = "failed"
	}
	recordAudit(m.db, m.logger, model.AuditEvent{
		Action: "macro_execute", TargetType: "terminal", TargetID: terminalID,
		Summary: summary, Outcome: outcome,
	})
	if err != nil {
		return fmt.Errorf("execute macro: %w", err)
	}
	return nil
}

func macroCommandTimeout(security model.AISecuritySettings) time.Duration {
	timeout := time.Duration(security.CommandTimeoutSeconds) * time.Second
	if timeout < time.Second {
		return time.Duration(defaultAISettings().Security.CommandTimeoutSeconds) * time.Second
	}
	return timeout
}

func macroCommandBlocked(command string, security model.AISecuritySettings) string {
	if proposal := classifyAICommand(command, security); proposal.Blocked {
		return proposal.BlockedReason
	}
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if proposal := classifyAICommand(line, security); proposal.Blocked {
			return proposal.BlockedReason
		}
	}
	return ""
}

func (m *MacroService) loadMacroSecuritySettings() model.AISecuritySettings {
	settings, err := store.LoadAISettings(m.db, defaultAISettings())
	if err != nil {
		return defaultAISettings().Security
	}
	return settings.Security
}
