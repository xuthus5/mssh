package service

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

const (
	maxMacroCommandBytes  = 32 * 1024
	maxMacroFilePathBytes = 4 * 1024
)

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
	macro.FilePath = normalizeMacroFilePath(macro.FilePath)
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
	macro.FilePath = normalizeMacroFilePath(macro.FilePath)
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
	commandRequired := strings.TrimSpace(macro.FilePath) == ""
	if err := validateMacroCommand(macro.Command, commandRequired); err != nil {
		return err
	}
	if err := validateStoredMacroFilePath(macro.FilePath); err != nil {
		return err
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

func validateMacroCommand(command string, required bool) error {
	command = normalizeMacroCommand(command)
	if strings.TrimSpace(command) == "" {
		if required {
			return fmt.Errorf("macro command is required")
		}
		return nil
	}
	if strings.ContainsRune(command, 0) {
		return fmt.Errorf("macro command contains NUL")
	}
	if len(command) > maxMacroCommandBytes {
		return fmt.Errorf("macro command exceeds size limit")
	}
	return nil
}

func validateStoredMacroFilePath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if strings.ContainsRune(path, 0) {
		return fmt.Errorf("macro file path contains NUL")
	}
	if len(path) > maxMacroFilePathBytes {
		return fmt.Errorf("macro file path exceeds size limit")
	}
	if _, err := validateLocalFilePath(path); err != nil {
		return fmt.Errorf("invalid macro file path: %w", err)
	}
	return nil
}

func normalizeMacroFilePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	cleaned, err := validateLocalFilePath(path)
	if err != nil {
		return path
	}
	return cleaned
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
