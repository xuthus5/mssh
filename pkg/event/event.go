package event

const (
	TerminalOutput             = "terminal:output"
	TerminalClosed             = "terminal:closed"
	TransferProgress           = "file:progress"
	TransferComplete           = "file:complete"
	TransferError              = "file:error"
	ConnectionState            = "session:state"
	ConnectionError            = "session:error"
	ConnectionAttempt          = "session:attempt"
	ConnectionProgress         = "session:progress"
	TunnelState                = "tunnel:state"
	HostKeyFingerprint         = "session:fingerprint"
	VaultLocked                = "security:vault-locked"
	AIAgentTaskChanged         = "ai:agent-task-changed"
	AIAgentStepChanged         = "ai:agent-step-changed"
	ExecutionApprovalRequested = "execution:approval-requested"
	ExecutionApprovalResolved  = "execution:approval-resolved"
)

type TerminalOutputPayload struct {
	TerminalID string `json:"terminal_id"`
	Sequence   uint64 `json:"sequence"`
	Data       []byte `json:"data"`
}

type ConnectionStatePayload struct {
	TerminalID string `json:"terminal_id"`
	AttemptID  string `json:"attempt_id,omitempty"`
	State      string `json:"state"`
}

type ConnectionProgressPayload struct {
	RequestID string `json:"request_id"`
	AttemptID string `json:"attempt_id"`
	Stage     string `json:"stage"`
}

type TransferProgressPayload struct {
	TaskID      string  `json:"task_id"`
	Status      string  `json:"status"`
	Transferred int64   `json:"transferred"`
	Total       int64   `json:"total"`
	Percent     float64 `json:"percent"`
	Speed       int64   `json:"speed"`
	ETA         int64   `json:"eta"`
}

type TransferErrorPayload struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
	Error  string `json:"error"`
}

type HostKeyPayload struct {
	RequestID    string   `json:"request_id,omitempty"`
	IsJumpHost   bool     `json:"is_jump_host,omitempty"`
	UsesJumpHost bool     `json:"uses_jump_host,omitempty"`
	AttemptID    string   `json:"attempt_id"`
	TerminalID   string   `json:"terminal_id"`
	Hostname     string   `json:"hostname"`
	Fingerprint  string   `json:"fingerprint"`
	Algorithm    string   `json:"algorithm"`
	Changed      bool     `json:"changed"`
	Expected     []string `json:"expected,omitempty"`
}
