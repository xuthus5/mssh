package service

import (
	"database/sql"
	"fmt"
	"strings"
)

const tmoutProtectionCommand = "export TMOUT=0 2>/dev/null || true"

const terminalShellProtectionSettingKey = "terminal.shell_protection"

func writeStartupCommand(pty terminalIO, command string) error {
	payload := startupCommandPayload(command)
	if payload == "" {
		return nil
	}
	if _, err := pty.Write([]byte(payload)); err != nil {
		return fmt.Errorf("write command: %w", err)
	}
	return nil
}

func startupCommandPayload(command string) string {
	command = strings.ReplaceAll(command, "\r\n", "\n")
	command = strings.ReplaceAll(command, "\r", "\n")
	command = strings.TrimRight(command, "\n")
	if command == "" {
		return ""
	}
	return command + "\n"
}

func startupCommandWithTMOUTProtection(command string) string {
	command = strings.TrimRight(command, "\r\n")
	if command == "" {
		return tmoutProtectionCommand
	}
	return tmoutProtectionCommand + "\n" + command
}

func (t *TerminalService) startupCommandWithShellProtection(command string) string {
	if terminalShellProtectionEnabled(t.sessionDB()) {
		return startupCommandWithTMOUTProtection(command)
	}
	return command
}

func (t *TerminalService) sessionDB() *sql.DB {
	if t == nil || t.sessionSvc == nil {
		return nil
	}
	return t.sessionSvc.db
}

func terminalShellProtectionEnabled(db *sql.DB) bool {
	if db == nil {
		return true
	}
	enabled, ok := readSettingBool(db, terminalShellProtectionSettingKey)
	return !ok || enabled
}
