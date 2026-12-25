package service

import "github.com/xuthus5/mssh/internal/model"

func (service *MCPService) status() (model.MCPServerStatus, error) {
	settings, err := service.loadSettings()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	token, _, err := service.secrets.get(mcpTokenAccount)
	if err != nil {
		service.logger.Warn("read MCP token failed; returning status without token", "error", err)
		token = ""
	}
	service.mu.Lock()
	server, running, lastError := service.server, service.running, service.lastError
	service.mu.Unlock()
	status := model.MCPServerStatus{
		Running: running, Port: settings.Port, AutoStart: settings.AutoStart,
		ExecutionMode: settings.ExecutionMode, CommandTimeoutSeconds: settings.CommandTimeoutSeconds,
		MaxOutputBytes: settings.MaxOutputBytes, Token: token, Error: lastError,
	}
	if server != nil {
		status.URL = server.url()
		status.Port = server.port()
		status.Running = true
	}
	return status, nil
}

func (service *MCPService) recordError(err error) {
	service.mu.Lock()
	service.lastError = err.Error()
	service.mu.Unlock()
}
