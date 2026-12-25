package model

import "time"

const (
	DefaultMCPServerPort          = 8765
	DefaultMCPCommandTimeoutSecs  = 60
	DefaultMCPMaxOutputBytes      = 64 * 1024
	DefaultMCPApprovalWaitSeconds = 120
)

type MCPExecutionMode string

const (
	MCPExecutionReadOnly      MCPExecutionMode = "read_only"
	MCPExecutionReadWrite     MCPExecutionMode = "read_write"
	MCPExecutionReadWriteAuto MCPExecutionMode = "read_write_auto"
	MCPExecutionYolo          MCPExecutionMode = "yolo"
)

type ExecutionRiskLevel string

const (
	ExecutionRiskReadOnly ExecutionRiskLevel = "l0_read_only"
	ExecutionRiskWrite    ExecutionRiskLevel = "l1_write"
	ExecutionRiskHigh     ExecutionRiskLevel = "l2_high"
	ExecutionRiskCritical ExecutionRiskLevel = "l3_critical"
)

type MCPServerSettings struct {
	Port                  int              `json:"port"`
	AutoStart             bool             `json:"auto_start"`
	ExecutionMode         MCPExecutionMode `json:"execution_mode"`
	CommandTimeoutSeconds int              `json:"command_timeout_seconds"`
	MaxOutputBytes        int              `json:"max_output_bytes"`
}

type MCPServerInput struct {
	Port                  int              `json:"port"`
	AutoStart             bool             `json:"auto_start"`
	ExecutionMode         MCPExecutionMode `json:"execution_mode"`
	CommandTimeoutSeconds int              `json:"command_timeout_seconds"`
	MaxOutputBytes        int              `json:"max_output_bytes"`
}

type MCPServerStatus struct {
	Running               bool             `json:"running"`
	URL                   string           `json:"url"`
	Token                 string           `json:"token"`
	Port                  int              `json:"port"`
	AutoStart             bool             `json:"auto_start"`
	ExecutionMode         MCPExecutionMode `json:"execution_mode"`
	CommandTimeoutSeconds int              `json:"command_timeout_seconds"`
	MaxOutputBytes        int              `json:"max_output_bytes"`
	Error                 string           `json:"error,omitempty"`
}

type ExecutionApprovalRequest struct {
	ID              string             `json:"id"`
	Source          string             `json:"source"`
	RiskLevel       ExecutionRiskLevel `json:"risk_level"`
	Tool            string             `json:"tool"`
	SessionID       int64              `json:"session_id"`
	SessionName     string             `json:"session_name"`
	Summary         string             `json:"summary"`
	CommandPreview  string             `json:"command_preview"`
	OperationDigest string             `json:"operation_digest,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	ExpiresAt       time.Time          `json:"expires_at"`
}

type ExecutionApprovalResolution struct {
	ID        string    `json:"id"`
	Approved  bool      `json:"approved"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

type MCPSessionSummary struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Username   string   `json:"username"`
	FolderID   *int64   `json:"folder_id,omitempty"`
	FolderName string   `json:"folder_name,omitempty"`
	Tags       []string `json:"tags"`
	Connected  bool     `json:"connected"`
}

type MCPMacroGroup struct {
	ID     int64      `json:"id"`
	Name   string     `json:"name"`
	Macros []MCPMacro `json:"macros"`
}

type MCPMacro struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Shortcut       string `json:"shortcut"`
	CommandPreview string `json:"command_preview"`
	FileBacked     bool   `json:"file_backed"`
}

type MCPCommandResult struct {
	SessionID  int64  `json:"session_id"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	ExitCode   int    `json:"exit_code"`
	Truncated  bool   `json:"truncated"`
	TimedOut   bool   `json:"timed_out"`
	DurationMS int64  `json:"duration_ms"`
}

func DefaultMCPServerSettings() MCPServerSettings {
	return MCPServerSettings{
		Port:                  DefaultMCPServerPort,
		ExecutionMode:         MCPExecutionReadWrite,
		CommandTimeoutSeconds: DefaultMCPCommandTimeoutSecs,
		MaxOutputBytes:        DefaultMCPMaxOutputBytes,
	}
}
