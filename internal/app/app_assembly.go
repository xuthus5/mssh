package app

import "github.com/xuthus5/mssh/internal/service"

func assembleApp(input serviceInitialization, runtime *service.CryptoRuntime, securitySvc *service.SecurityService, sessionSvc *service.SessionService, terminalSvc *service.TerminalService, fileSvc *service.FileService, serialSvc *service.SerialService, tunnelSvc *service.TunnelService, logSvc *service.LogService, themeSvc *service.ThemeService, syncSvc *service.SyncService, settingSvc *service.SettingService) *App {
	macroSvc := service.NewMacroService(input.db, terminalSvc, input.logger)
	mcpSvc := service.NewMCPService(input.db, input.keychain, sessionSvc, macroSvc, input.eventBus, input.logger)
	aiSvc := newAIService(input, sessionSvc, terminalSvc, mcpSvc)
	return &App{
		DB:             input.db,
		Keychain:       input.keychain,
		Session:        sessionSvc,
		Terminal:       terminalSvc,
		File:           fileSvc,
		Tunnel:         tunnelSvc,
		Key:            service.NewKeyService(input.db, runtime, input.logger),
		Macro:          macroSvc,
		CommandHistory: service.NewCommandHistoryService(input.db, input.logger),
		Theme:          themeSvc,
		Log:            logSvc,
		Sync:           syncSvc,
		Setting:        settingSvc,
		About:          service.NewAboutService(input.opts.ProxyManager, service.WithAboutLogger(input.logger), service.WithAboutAutoUpdateSource(settingSvc)),
		Font:           service.NewFontService(input.logger),
		Audit:          service.NewAuditService(input.db, input.logger),
		AssetCatalog:   service.NewAssetCatalogService(input.db, input.logger),
		AI:             aiSvc,
		MCP:            mcpSvc,
		Security:       securitySvc,
		Serial:         serialSvc,
		logger:         input.logger,
		proxyManager:   input.opts.ProxyManager,
	}
}

func newAIService(input serviceInitialization, sessionSvc *service.SessionService, terminalSvc *service.TerminalService, mcpSvc *service.MCPService) *service.AIService {
	return service.NewAIService(input.db, terminalSvc, input.keychain, input.logger,
		service.WithAIProxy(input.opts.ProxyManager),
		service.WithAIModelsDevDataDir(input.opts.DataDir),
		service.WithAIAgentRuntime(sessionSvc, input.eventBus),
		service.WithAIMCPRunningChecker(mcpSvc.IsRunning))
}
