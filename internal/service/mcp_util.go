package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/xuthus5/mssh/internal/model"
)

func commandDigest(command string) string {
	sum := sha256.Sum256([]byte(command))
	return hex.EncodeToString(sum[:])
}

func commandPreview(command string, redactionPatterns []string) string {
	value := redactAIText(command, redactionPatterns)
	value = strings.TrimSpace(sanitizeMCPOutput(value))
	return truncateMCPText(value, mcpCommandPreviewMax)
}

func truncateMCPText(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

func validateMCPCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return fmt.Errorf("command is required")
	}
	if strings.ContainsRune(command, 0) {
		return fmt.Errorf("command contains NUL")
	}
	if len(command) > maxMacroCommandBytes {
		return fmt.Errorf("command exceeds %d bytes", maxMacroCommandBytes)
	}
	return nil
}

func resolveMCPTimeout(configured, requested int) int {
	if requested <= 0 || requested > configured {
		return configured
	}
	return requested
}

func validateMCPTimeout(requested, maximum int) error {
	if requested < 0 || requested > maximum {
		return fmt.Errorf("timeout_seconds must be between 1 and %d", maximum)
	}
	return nil
}

func (service *MCPService) auditExecution(tool string, sessionID int64, mode model.MCPExecutionMode, risk model.ExecutionRiskLevel, outcome string) {
	summary := fmt.Sprintf("MCP %s (mode=%s, risk=%s)", tool, mode, risk)
	recordAudit(service.db, service.logger, model.AuditEvent{
		Action: strings.TrimPrefix(tool, "mssh_"), TargetType: "session", TargetID: fmt.Sprint(sessionID),
		SessionID: &sessionID, Summary: summary, Outcome: outcome,
	})
}
