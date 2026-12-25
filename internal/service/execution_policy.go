package service

import (
	"regexp"
	"strings"

	"github.com/xuthus5/mssh/internal/model"
)

type executionPolicy struct {
	mode model.MCPExecutionMode
}

func newExecutionPolicy(mode model.MCPExecutionMode) executionPolicy {
	if !validMCPExecutionMode(mode) {
		mode = model.MCPExecutionReadWrite
	}
	return executionPolicy{mode: mode}
}

func (policy executionPolicy) evaluate(risk model.ExecutionRiskLevel) model.ExecutionPolicyResult {
	if !validExecutionRiskLevel(risk) {
		risk = model.ExecutionRiskCritical
	}
	result := model.ExecutionPolicyResult{RiskLevel: risk}
	switch policy.mode {
	case model.MCPExecutionReadOnly:
		if risk == model.ExecutionRiskReadOnly {
			result.Decision, result.Reason = model.ExecutionAllow, "read-only execution mode"
		} else {
			result.Decision, result.Reason = model.ExecutionDeny, "read-only execution mode blocks mutations"
		}
	case model.MCPExecutionReadWrite:
		if risk == model.ExecutionRiskReadOnly {
			result.Decision, result.Reason = model.ExecutionAllow, "read-only operation"
		} else {
			result.Decision, result.Reason = model.ExecutionRequireApproval, "write operation requires approval"
		}
	case model.MCPExecutionReadWriteAuto:
		switch risk {
		case model.ExecutionRiskReadOnly, model.ExecutionRiskWrite:
			result.Decision, result.Reason = model.ExecutionAllow, "read/write mode allows non-destructive operation"
		case model.ExecutionRiskHigh:
			result.Decision, result.Reason = model.ExecutionRequireApproval, "high-risk operation requires approval"
		default:
			result.Decision, result.Reason = model.ExecutionRequireApproval, "critical operation requires approval"
		}
	case model.MCPExecutionYolo:
		result.Decision, result.Reason = model.ExecutionAllow, "yolo mode bypasses command approval"
	default:
		result.Decision, result.Reason, result.Blocked = model.ExecutionDeny, "unsupported execution mode", true
	}
	if result.Decision == model.ExecutionDeny {
		result.Blocked = true
	}
	return result
}

func classifyExecutionRisk(command string, denyPatterns []string) model.ExecutionRiskLevel {
	command = strings.TrimSpace(command)
	if command == "" {
		return model.ExecutionRiskHigh
	}
	risk := model.ExecutionRiskReadOnly
	lines := strings.Split(command, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lineRisk := classifyExecutionLine(line, denyPatterns)
		if executionRiskRank(lineRisk) > executionRiskRank(risk) {
			risk = lineRisk
		}
	}
	return risk
}

func classifyExecutionLine(command string, denyPatterns []string) model.ExecutionRiskLevel {
	if isHardBlockedCommand(command) {
		return model.ExecutionRiskCritical
	}
	proposal := classifyAICommand(command, model.AISecuritySettings{DenyPatterns: denyPatterns})
	if proposal.Blocked {
		return model.ExecutionRiskCritical
	}
	if isClearlyReadOnly(command) {
		return model.ExecutionRiskReadOnly
	}
	if isClearlyDestructive(command) {
		return model.ExecutionRiskHigh
	}
	return model.ExecutionRiskWrite
}

func isClearlyReadOnly(command string) bool {
	if aiUnsafeReadOnlyPattern.MatchString(command) || strings.ContainsAny(command, ">") || matchedBuiltinPattern(command, aiMutatingReadPatterns) {
		return false
	}
	return isKnownReadOnlyCommand(command)
}

func isKnownReadOnlyCommand(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	base := fields[0]
	readOnly := map[string]struct{}{
		"pwd": {}, "whoami": {}, "id": {}, "uname": {}, "hostname": {}, "date": {},
		"uptime": {}, "df": {}, "free": {}, "ps": {}, "env": {}, "printenv": {},
		"ls": {}, "find": {}, "cat": {}, "head": {}, "tail": {}, "stat": {},
		"systemctl": {}, "journalctl": {}, "docker": {}, "podman": {}, "ss": {},
	}
	if _, ok := readOnly[base]; !ok {
		return false
	}
	if (base == "systemctl" || base == "journalctl" || base == "docker" || base == "podman") && len(fields) < 2 {
		return false
	}
	if base == "systemctl" && !strings.Contains(command, " status") {
		return false
	}
	if base == "journalctl" && !containsReadOnlyJournalFlag(command) {
		return false
	}
	if base == "docker" || base == "podman" {
		if len(fields) < 2 || fields[1] != "ps" && fields[1] != "inspect" && fields[1] != "logs" {
			return false
		}
	}
	return true
}

func containsReadOnlyJournalFlag(command string) bool {
	return !strings.Contains(command, " --vacuum") && !strings.Contains(command, " --rotate") &&
		!strings.Contains(command, " --flush") && !strings.Contains(command, " --sync")
}

func isClearlyDestructive(command string) bool {
	lower := strings.ToLower(command)
	for _, pattern := range destructiveExecutionPatterns {
		if pattern.MatchString(lower) {
			return true
		}
	}
	return false
}

var destructiveExecutionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s`),
	regexp.MustCompile(`\bmv\s`),
	regexp.MustCompile(`\bchmod\s`),
	regexp.MustCompile(`\bchown\s`),
	regexp.MustCompile(`\b(?:p)?kill\b`),
	regexp.MustCompile(`\bsystemctl\s+(?:restart|stop|disable|mask)\b`),
	regexp.MustCompile(`\bservice\s`),
	regexp.MustCompile(`\b(?:apt|apt-get|yum|dnf|apk|pacman)\s`),
	regexp.MustCompile(`\btruncate\s`),
	regexp.MustCompile(`\bcurl\b.*\|\s*(?:ba)?sh\b`),
}

func isHardBlockedCommand(command string) bool {
	lower := strings.ToLower(command)
	patterns := []string{"rm -rf /", "rm -fr /", "mkfs", "fdisk", "cfdisk", "sfdisk", "parted", "shutdown", "reboot", "poweroff", "halt", "dd if=", "iptables -f", "nft flush"}
	for _, pattern := range patterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

func executionRiskRank(risk model.ExecutionRiskLevel) int {
	switch risk {
	case model.ExecutionRiskReadOnly:
		return 0
	case model.ExecutionRiskWrite:
		return 1
	case model.ExecutionRiskHigh:
		return 2
	case model.ExecutionRiskCritical:
		return 3
	default:
		return 2
	}
}

func validMCPExecutionMode(mode model.MCPExecutionMode) bool {
	switch mode {
	case model.MCPExecutionReadOnly, model.MCPExecutionReadWrite, model.MCPExecutionReadWriteAuto, model.MCPExecutionYolo:
		return true
	default:
		return false
	}
}

func validExecutionRiskLevel(risk model.ExecutionRiskLevel) bool {
	switch risk {
	case model.ExecutionRiskReadOnly, model.ExecutionRiskWrite, model.ExecutionRiskHigh, model.ExecutionRiskCritical:
		return true
	default:
		return false
	}
}

func executionRiskForAI(risk model.AICommandRisk) model.ExecutionRiskLevel {
	switch risk {
	case model.AICommandRiskReadOnly:
		return model.ExecutionRiskReadOnly
	case model.AICommandRiskModify:
		return model.ExecutionRiskWrite
	case model.AICommandRiskHigh:
		return model.ExecutionRiskHigh
	default:
		return model.ExecutionRiskCritical
	}
}
