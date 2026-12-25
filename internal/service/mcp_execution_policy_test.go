package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/xuthus5/mssh/internal/model"
)

func TestExecutionPolicyMatrix(t *testing.T) {
	matrix := map[model.MCPExecutionMode]map[model.ExecutionRiskLevel]model.ExecutionDecision{
		model.MCPExecutionReadOnly: {
			model.ExecutionRiskReadOnly: model.ExecutionAllow,
			model.ExecutionRiskWrite:    model.ExecutionDeny,
			model.ExecutionRiskHigh:     model.ExecutionDeny,
			model.ExecutionRiskCritical: model.ExecutionDeny,
		},
		model.MCPExecutionReadWrite: {
			model.ExecutionRiskReadOnly: model.ExecutionAllow,
			model.ExecutionRiskWrite:    model.ExecutionRequireApproval,
			model.ExecutionRiskHigh:     model.ExecutionRequireApproval,
			model.ExecutionRiskCritical: model.ExecutionRequireApproval,
		},
		model.MCPExecutionReadWriteAuto: {
			model.ExecutionRiskReadOnly: model.ExecutionAllow,
			model.ExecutionRiskWrite:    model.ExecutionAllow,
			model.ExecutionRiskHigh:     model.ExecutionRequireApproval,
			model.ExecutionRiskCritical: model.ExecutionRequireApproval,
		},
		model.MCPExecutionYolo: {
			model.ExecutionRiskReadOnly: model.ExecutionAllow,
			model.ExecutionRiskWrite:    model.ExecutionAllow,
			model.ExecutionRiskHigh:     model.ExecutionAllow,
			model.ExecutionRiskCritical: model.ExecutionAllow,
		},
	}
	for mode, risks := range matrix {
		for risk, expected := range risks {
			result := newExecutionPolicy(mode).evaluate(risk)
			assert.Equal(t, expected, result.Decision, "%s/%s", mode, risk)
			assert.Equal(t, risk, result.RiskLevel)
			assert.NotEmpty(t, result.Reason)
			assert.Equal(t, expected == model.ExecutionDeny, result.Blocked)
		}
	}
}

func TestExecutionPolicyFallbacks(t *testing.T) {
	result := newExecutionPolicy("invalid").evaluate(model.ExecutionRiskWrite)
	assert.Equal(t, model.ExecutionRequireApproval, result.Decision)

	result = newExecutionPolicy(model.MCPExecutionReadOnly).evaluate("invalid")
	assert.Equal(t, model.ExecutionRiskCritical, result.RiskLevel)
	assert.Equal(t, model.ExecutionDeny, result.Decision)
}

func TestClassifyExecutionRisk(t *testing.T) {
	cases := []struct {
		name     string
		command  string
		deny     []string
		expected model.ExecutionRiskLevel
	}{
		{name: "empty", command: " ", expected: model.ExecutionRiskHigh},
		{name: "readonly", command: "systemctl status nginx", expected: model.ExecutionRiskReadOnly},
		{name: "docker ps", command: "docker ps", expected: model.ExecutionRiskReadOnly},
		{name: "write", command: "touch /tmp/file", expected: model.ExecutionRiskWrite},
		{name: "destructive", command: "rm /tmp/file", expected: model.ExecutionRiskHigh},
		{name: "critical", command: "rm -rf /", expected: model.ExecutionRiskCritical},
		{name: "multiline highest", command: "ls\ntouch /tmp/file", expected: model.ExecutionRiskWrite},
		{name: "custom deny", command: "echo forbidden-operation", deny: []string{"forbidden-operation"}, expected: model.ExecutionRiskCritical},
		{name: "shell operator", command: "ls | cat", expected: model.ExecutionRiskWrite},
		{name: "journal vacuum", command: "journalctl --vacuum-time=1d", expected: model.ExecutionRiskWrite},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, classifyExecutionRisk(testCase.command, testCase.deny))
		})
	}
}

func TestReadOnlyCommandClassification(t *testing.T) {
	for _, command := range []string{"pwd", "systemctl status nginx", "journalctl -u nginx", "docker ps", "docker logs app", "podman inspect app"} {
		assert.Equal(t, model.ExecutionRiskReadOnly, classifyExecutionRisk(command, nil), command)
	}
	for _, command := range []string{"systemctl", "journalctl", "systemctl restart nginx", "journalctl --rotate", "docker run app", "docker ps -a --format {{.ID}} | cat", "find /tmp -delete"} {
		assert.NotEqual(t, model.ExecutionRiskReadOnly, classifyExecutionRisk(command, nil), command)
	}
}

func TestExecutionRiskHelpers(t *testing.T) {
	assert.Equal(t, 0, executionRiskRank(model.ExecutionRiskReadOnly))
	assert.Equal(t, 1, executionRiskRank(model.ExecutionRiskWrite))
	assert.Equal(t, 2, executionRiskRank(model.ExecutionRiskHigh))
	assert.Equal(t, 3, executionRiskRank(model.ExecutionRiskCritical))
	assert.Equal(t, 2, executionRiskRank("unknown"))

	assert.True(t, validMCPExecutionMode(model.MCPExecutionYolo))
	assert.False(t, validMCPExecutionMode("bad"))
	assert.True(t, validExecutionRiskLevel(model.ExecutionRiskCritical))
	assert.False(t, validExecutionRiskLevel("bad"))

	assert.Equal(t, model.ExecutionRiskReadOnly, executionRiskForAI(model.AICommandRiskReadOnly))
	assert.Equal(t, model.ExecutionRiskWrite, executionRiskForAI(model.AICommandRiskModify))
	assert.Equal(t, model.ExecutionRiskHigh, executionRiskForAI(model.AICommandRiskHigh))
	assert.Equal(t, model.ExecutionRiskCritical, executionRiskForAI(model.AICommandRiskBlocked))

	assert.True(t, isHardBlockedCommand("sudo reboot"))
	assert.False(t, isHardBlockedCommand("echo hello"))
	assert.True(t, containsReadOnlyJournalFlag("journalctl -u app"))
	assert.False(t, containsReadOnlyJournalFlag("journalctl --flush"))
}
