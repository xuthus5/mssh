package model

const (
	ExecutionSourceAI  = "ai_agent"
	ExecutionSourceMCP = "mcp"
)

type ExecutionDecision string

const (
	ExecutionAllow           ExecutionDecision = "allow"
	ExecutionRequireApproval ExecutionDecision = "require_approval"
	ExecutionDeny            ExecutionDecision = "deny"
)

type ExecutionPolicyResult struct {
	RiskLevel ExecutionRiskLevel `json:"risk_level"`
	Decision  ExecutionDecision  `json:"decision"`
	Reason    string             `json:"reason"`
	Blocked   bool               `json:"blocked"`
}
