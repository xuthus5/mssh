package service

import (
	"database/sql"
	"errors"
	"log/slog"
	"sync"

	"github.com/xuthus5/mssh/internal/crypto"
	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

const (
	mcpKeychainService    = "mssh.mcp"
	mcpTokenAccount       = "server-token"
	legacyMCPTokenAccount = "agent-mcp"
	mcpRequestLimitBytes  = 1024 * 1024
)

var errMCPServiceStopped = errors.New("MCP service is stopped")

type MCPService struct {
	db        *sql.DB
	secrets   *aiSecretStore
	sessions  *SessionService
	macros    *MacroService
	logger    *slog.Logger
	approvals *ExecutionApprovalCoordinator
	executor  mcpCommandExecutor
	keychain  crypto.KeychainAdapter
	server    *mcpHTTPServer
	gate      serviceOperationGate
	lifecycle sync.Mutex
	mu        sync.Mutex
	lastError string
	running   bool
}

func NewMCPService(db *sql.DB, keychain crypto.KeychainAdapter, sessions *SessionService, macros *MacroService, eventBus EventBus, logger *slog.Logger) *MCPService {
	if logger == nil {
		logger = slog.Default()
	}
	service := &MCPService{
		db: db, keychain: keychain, secrets: newKeychainSecretStore(keychain, mcpKeychainService, "MCP"),
		sessions: sessions, macros: macros, logger: logger, approvals: NewExecutionApprovalCoordinator(eventBus, logger),
	}
	service.executor = newMCPSessionExecutor(sessions, logger)
	return service
}

func (service *MCPService) initialize() error {
	settings, err := service.ensureInitialSettings()
	if err != nil {
		return err
	}
	if _, err := service.ensureToken(); err != nil {
		return err
	}
	if settings.AutoStart {
		if _, err := service.Start(); err != nil {
			service.mu.Lock()
			service.lastError = err.Error()
			service.mu.Unlock()
			service.logger.Warn("auto-start MCP server failed", "error", err)
		}
	}
	return nil
}

func (service *MCPService) ensureInitialSettings() (model.MCPServerSettings, error) {
	settings, found, err := store.LoadMCPServerSettings(service.db, model.DefaultMCPServerSettings())
	if err != nil || found {
		return settings, err
	}
	settings = service.migrateLegacySettings(settings)
	if err := validateMCPServerSettings(settings); err != nil {
		return model.MCPServerSettings{}, err
	}
	if err := store.SaveMCPServerSettings(service.db, settings); err != nil {
		return model.MCPServerSettings{}, err
	}
	return settings, nil
}

func (service *MCPService) loadSettings() (model.MCPServerSettings, error) {
	settings, _, err := store.LoadMCPServerSettings(service.db, model.DefaultMCPServerSettings())
	if err != nil {
		return model.MCPServerSettings{}, err
	}
	return settings, validateMCPServerSettings(settings)
}

func (service *MCPService) beginOperation() (func(), error) {
	if service == nil || service.db == nil {
		return nil, errors.New("MCP service is unavailable")
	}
	finish, err := service.gate.begin(errMCPServiceStopped)
	if err != nil {
		return nil, err
	}
	return finish, nil
}

func (service *MCPService) GetStatus() (model.MCPServerStatus, error) {
	finish, err := service.beginOperation()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	defer finish()
	return service.status()
}

func (service *MCPService) UpdateSettings(input model.MCPServerInput) (model.MCPServerStatus, error) {
	finish, err := service.beginOperation()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	defer finish()
	service.lifecycle.Lock()
	defer service.lifecycle.Unlock()
	settings := model.MCPServerSettings(input)
	if err := validateMCPServerSettings(settings); err != nil {
		return model.MCPServerStatus{}, err
	}
	service.mu.Lock()
	running := service.running
	active := service.server
	service.mu.Unlock()
	if running && active != nil && settings.Port != active.port() {
		return model.MCPServerStatus{}, errors.New("stop the MCP server before changing its port")
	}
	if err := store.SaveMCPServerSettings(service.db, settings); err != nil {
		return model.MCPServerStatus{}, err
	}
	service.mu.Lock()
	service.lastError = ""
	service.mu.Unlock()
	return service.status()
}

// GetServerConfig returns only the non-secret connection settings for a client.
func (service *MCPService) GetServerConfig() (model.MCPServerStatus, error) {
	status, err := service.GetStatus()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	status.Token = ""
	return status, nil
}

func (service *MCPService) Start() (model.MCPServerStatus, error) {
	finish, err := service.beginOperation()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	defer finish()
	return service.start()
}

func (service *MCPService) start() (model.MCPServerStatus, error) {
	service.lifecycle.Lock()
	defer service.lifecycle.Unlock()
	settings, err := service.loadSettings()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	service.mu.Lock()
	if service.running {
		service.mu.Unlock()
		return service.status()
	}
	service.mu.Unlock()
	token, err := service.ensureToken()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	server, err := startMCPHTTPServer(service, settings, token, service.logger)
	if err != nil {
		service.recordError(err)
		return model.MCPServerStatus{}, err
	}
	service.mu.Lock()
	service.server = server
	service.running = true
	service.lastError = ""
	service.mu.Unlock()
	return service.status()
}

func (service *MCPService) Stop() error {
	finish, err := service.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	return service.stop()
}

func (service *MCPService) stop() error {
	service.lifecycle.Lock()
	defer service.lifecycle.Unlock()
	service.mu.Lock()
	server := service.server
	service.server = nil
	service.running = false
	service.mu.Unlock()
	service.approvals.CancelAll("MCP server stopped")
	var shutdownErr error
	if server != nil {
		shutdownErr = server.stop()
	}
	service.mu.Lock()
	executor := service.executor
	service.executor = newMCPSessionExecutor(service.sessions, service.logger)
	service.mu.Unlock()
	closeErr := executor.Close()
	return errors.Join(shutdownErr, closeErr)
}

func (service *MCPService) RegenerateToken() (model.MCPServerStatus, error) {
	finish, err := service.beginOperation()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	defer finish()
	token, err := randomAIAgentToken()
	if err != nil {
		return model.MCPServerStatus{}, err
	}
	_ = service.secrets.set(mcpTokenAccount, token)
	service.mu.Lock()
	server := service.server
	service.mu.Unlock()
	if server != nil {
		server.setToken(token)
	}
	return service.status()
}

func (service *MCPService) ListPendingApprovals() []model.ExecutionApprovalRequest {
	if service == nil {
		return []model.ExecutionApprovalRequest{}
	}
	return service.approvals.ListPending()
}

//wails:ignore
func (service *MCPService) IsRunning() bool {
	if service == nil {
		return false
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	return service.running
}

// Initialize loads persisted settings, migrates legacy MCP values, and starts
// the server when auto-start is enabled.
//
//wails:ignore
func (service *MCPService) Initialize() error {
	if service == nil {
		return errMCPServiceStopped
	}
	return service.initialize()
}

func (service *MCPService) ResolveApproval(id string, approved bool) error {
	return service.approvals.Resolve(id, approved)
}

//wails:ignore
func (service *MCPService) Shutdown() {
	if service == nil {
		return
	}
	service.gate.stop()
	service.mu.Lock()
	server := service.server
	service.mu.Unlock()
	if server != nil {
		server.cancel()
	}
	service.approvals.CancelAll("MCP service shutting down")
	service.gate.wait()
	if err := service.stop(); err != nil {
		service.logger.Warn("stop MCP service during shutdown failed", "error", err)
	}
	service.secrets.clearMemory()
}
