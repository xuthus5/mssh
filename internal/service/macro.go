package service

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

const maxMacroCommandBytes = 32 * 1024

const (
	maxMacroNameRunes     = 128
	maxMacroShortcutRunes = 64
	maxMacroSortOrder     = 1_000_000
)

type MacroService struct {
	db        *sql.DB
	terminals terminalCommandWriter
	logger    *slog.Logger
	lifecycle macroServiceLifecycle
}

func NewMacroService(db *sql.DB, terminals *TerminalService, logger *slog.Logger) *MacroService {
	var terminalWriter terminalCommandWriter
	if terminals != nil {
		terminalWriter = terminals
	}
	return &MacroService{db: db, terminals: terminalWriter, logger: logger}
}

func (m *MacroService) List() ([]model.Macro, error) {
	_, finish, err := m.beginOperation()
	if err != nil {
		return nil, err
	}
	defer finish()
	return store.ListMacros(m.db)
}

func (m *MacroService) ListGroups() ([]model.MacroGroup, error) {
	_, finish, err := m.beginOperation()
	if err != nil {
		return nil, err
	}
	defer finish()
	return store.ListMacroGroups(m.db)
}

func (m *MacroService) CreateGroup(input model.MacroGroupInput) (*model.MacroGroup, error) {
	_, finish, err := m.beginOperation()
	if err != nil {
		return nil, err
	}
	defer finish()
	group := model.MacroGroup{ID: input.ID, Name: input.Name, SortOrder: input.SortOrder}
	if err = validateMacroGroupPayload(group); err != nil {
		return nil, err
	}
	return store.CreateMacroGroup(m.db, group)
}

func (m *MacroService) UpdateGroup(input model.MacroGroupInput) error {
	_, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	group := model.MacroGroup{ID: input.ID, Name: input.Name, SortOrder: input.SortOrder}
	if group.ID <= 0 {
		return fmt.Errorf("invalid macro group id")
	}
	if err = validateMacroGroupPayload(group); err != nil {
		return err
	}
	return store.UpdateMacroGroup(m.db, group)
}

func (m *MacroService) DeleteGroup(id int64) error {
	_, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	if id <= 0 {
		return fmt.Errorf("invalid macro group id")
	}
	return store.DeleteMacroGroup(m.db, id)
}

func (m *MacroService) Create(input model.MacroInput) (*model.Macro, error) {
	_, finish, err := m.beginOperation()
	if err != nil {
		return nil, err
	}
	defer finish()
	macro := input.Macro()
	macro.Command = normalizeMacroCommand(macro.Command)
	if err = validateMacroPayload(macro); err != nil {
		return nil, err
	}
	m.logger.Info("creating macro", "name", macro.Name)
	return store.CreateMacro(m.db, macro)
}

func (m *MacroService) Update(input model.MacroInput) error {
	_, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	macro := input.Macro()
	if macro.ID <= 0 {
		return fmt.Errorf("invalid macro id")
	}
	macro.Command = normalizeMacroCommand(macro.Command)
	if err = validateMacroPayload(macro); err != nil {
		return err
	}
	m.logger.Info("updating macro", "id", macro.ID, "name", macro.Name)
	return store.UpdateMacro(m.db, macro)
}

func validateMacroPayload(macro model.Macro) error {
	name := strings.TrimSpace(macro.Name)
	if name == "" {
		return fmt.Errorf("macro name is required")
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("macro name contains NUL")
	}
	if utf8.RuneCountInString(name) > maxMacroNameRunes {
		return fmt.Errorf("macro name must not exceed %d characters", maxMacroNameRunes)
	}
	if strings.TrimSpace(macro.Command) == "" {
		return fmt.Errorf("macro command is required")
	}
	if strings.ContainsRune(macro.Command, 0) {
		return fmt.Errorf("macro command contains NUL")
	}
	if len(macro.Command) > maxMacroCommandBytes {
		return fmt.Errorf("macro command exceeds size limit")
	}
	shortcut := strings.TrimSpace(macro.Shortcut)
	if strings.ContainsRune(shortcut, 0) {
		return fmt.Errorf("macro shortcut contains NUL")
	}
	if utf8.RuneCountInString(shortcut) > maxMacroShortcutRunes {
		return fmt.Errorf("macro shortcut must not exceed %d characters", maxMacroShortcutRunes)
	}
	if macro.DelayMs < 0 || macro.DelayMs > 60_000 {
		return fmt.Errorf("macro delay must be between 0 and 60000 ms")
	}
	if macro.GroupID < 0 {
		return fmt.Errorf("invalid macro group id")
	}
	if macro.SortOrder < 0 || macro.SortOrder > maxMacroSortOrder {
		return fmt.Errorf("macro sort order must be between 0 and %d", maxMacroSortOrder)
	}
	return nil
}

func validateMacroGroupPayload(group model.MacroGroup) error {
	name := strings.TrimSpace(group.Name)
	if name == "" {
		return fmt.Errorf("macro group name is required")
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("macro group name contains NUL")
	}
	if utf8.RuneCountInString(name) > maxMacroNameRunes {
		return fmt.Errorf("macro group name must not exceed %d characters", maxMacroNameRunes)
	}
	if group.SortOrder < 0 || group.SortOrder > maxMacroSortOrder {
		return fmt.Errorf("macro group sort order must be between 0 and %d", maxMacroSortOrder)
	}
	return nil
}

func normalizeMacroCommand(command string) string {
	command = strings.ReplaceAll(command, "\r\n", "\n")
	return strings.ReplaceAll(command, "\r", "\n")
}

func macroCommandWithEnter(command string) string {
	command = normalizeMacroCommand(command)
	if strings.HasSuffix(command, "\n") {
		return command
	}
	return command + "\n"
}

func (m *MacroService) Delete(id int64) error {
	_, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	if id <= 0 {
		return fmt.Errorf("invalid macro id")
	}
	m.logger.Info("deleting macro", "id", id)
	return store.DeleteMacro(m.db, id)
}

func (m *MacroService) Execute(terminalID, command string) error {
	operationContext, finish, err := m.beginOperation()
	if err != nil {
		return err
	}
	defer finish()
	if strings.TrimSpace(terminalID) == "" {
		return fmt.Errorf("invalid terminal id")
	}
	command = normalizeMacroCommand(command)
	if strings.TrimSpace(command) == "" {
		return fmt.Errorf("macro command is required")
	}
	security := m.loadMacroSecuritySettings()
	if blocked := macroCommandBlocked(command, security); blocked != "" {
		recordAudit(m.db, m.logger, model.AuditEvent{
			Action: "macro_execute", TargetType: "terminal", TargetID: terminalID,
			Summary: "宏执行被策略阻断", Outcome: "blocked",
		})
		return fmt.Errorf("macro blocked: %s", blocked)
	}
	if len(command) > maxMacroCommandBytes {
		recordAudit(m.db, m.logger, model.AuditEvent{
			Action: "macro_execute", TargetType: "terminal", TargetID: terminalID,
			Summary: "宏执行命令过长", Outcome: "blocked",
		})
		return fmt.Errorf("macro command exceeds size limit")
	}
	m.logger.Info("executing macro", "terminalID", terminalID)
	if m.terminals == nil {
		return fmt.Errorf("execute macro: no terminal service available")
	}
	timeout := time.Duration(security.CommandTimeoutSeconds) * time.Second
	if timeout < time.Second {
		timeout = time.Duration(defaultAISettings().Security.CommandTimeoutSeconds) * time.Second
	}
	err = writeTerminalWithContext(operationContext, m.terminals, terminalID, macroCommandWithEnter(command), timeout)
	outcome := "success"
	if err != nil {
		outcome = "failed"
	}
	recordAudit(m.db, m.logger, model.AuditEvent{
		Action: "macro_execute", TargetType: "terminal", TargetID: terminalID,
		Summary: "宏执行", Outcome: outcome,
	})
	if err != nil {
		return fmt.Errorf("execute macro: %w", err)
	}
	return nil
}

func macroCommandBlocked(command string, security model.AISecuritySettings) string {
	if proposal := classifyAICommand(command, security); proposal.Blocked {
		return proposal.BlockedReason
	}
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if proposal := classifyAICommand(line, security); proposal.Blocked {
			return proposal.BlockedReason
		}
	}
	return ""
}

func (m *MacroService) loadMacroSecuritySettings() model.AISecuritySettings {
	settings, err := store.LoadAISettings(m.db, defaultAISettings())
	if err != nil {
		return defaultAISettings().Security
	}
	return settings.Security
}
