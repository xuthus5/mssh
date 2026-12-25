package service

import (
	"fmt"

	"github.com/xuthus5/mssh/internal/model"
)

func validateMCPServerSettings(settings model.MCPServerSettings) error {
	if settings.Port < 1 || settings.Port > 65535 {
		return fmt.Errorf("MCP server port must be between 1 and 65535")
	}
	if !validMCPExecutionMode(settings.ExecutionMode) {
		return fmt.Errorf("unsupported MCP execution mode %s", settings.ExecutionMode)
	}
	if settings.CommandTimeoutSeconds < 1 || settings.CommandTimeoutSeconds > 300 {
		return fmt.Errorf("MCP command timeout must be between 1 and 300 seconds")
	}
	if settings.MaxOutputBytes < 1024 || settings.MaxOutputBytes > 4*1024*1024 {
		return fmt.Errorf("MCP max output must be between 1024 and 4194304 bytes")
	}
	return nil
}
