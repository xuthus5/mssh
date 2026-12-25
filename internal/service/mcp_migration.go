package service

import (
	"fmt"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

func (service *MCPService) migrateLegacySettings(settings model.MCPServerSettings) model.MCPServerSettings {
	port, found, err := store.LoadLegacyAIMCPPort(service.db)
	if err != nil {
		service.logger.Warn("load legacy MCP settings failed", "error", err)
		return settings
	}
	if found && port > 0 && port <= 65535 {
		settings.Port = port
	}
	return settings
}

func (service *MCPService) migrateLegacyToken() bool {
	if service.keychain == nil || !service.keychain.IsAvailable() {
		return false
	}
	data, err := service.keychain.Get(aiKeychainService, legacyMCPTokenAccount)
	if err != nil || len(data) == 0 {
		return false
	}
	if err := service.keychain.Set(mcpKeychainService, mcpTokenAccount, data); err != nil {
		service.logger.Warn("persist migrated MCP token failed", "error", err)
		return false
	}
	if err := service.keychain.Delete(aiKeychainService, legacyMCPTokenAccount); err != nil {
		service.logger.Warn("remove legacy MCP token failed", "error", err)
	}
	return true
}

func (service *MCPService) ensureToken() (string, error) {
	token, exists, err := service.secrets.get(mcpTokenAccount)
	if err != nil {
		return service.createVolatileToken(err)
	}
	if exists {
		return token, nil
	}
	if service.migrateLegacyToken() {
		token, exists, err = service.secrets.get(mcpTokenAccount)
		if err != nil {
			return service.createVolatileToken(err)
		}
		if exists {
			return token, nil
		}
	}
	token, err = randomAIAgentToken()
	if err != nil {
		return "", err
	}
	if !service.secrets.set(mcpTokenAccount, token) {
		service.logger.Warn("persist MCP token failed; using an in-memory token")
	}
	return token, nil
}

func (service *MCPService) createVolatileToken(cause error) (string, error) {
	token, err := randomAIAgentToken()
	if err != nil {
		return "", fmt.Errorf("generate fallback MCP token: %w", err)
	}
	service.logger.Warn("read MCP token failed; using an in-memory token", "error", cause)
	service.secrets.replaceVolatile(mcpTokenAccount, []byte(token))
	return token, nil
}
