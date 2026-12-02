package service

import (
	"fmt"
	"strings"
)

const tmoutProtectionCommand = "export TMOUT=0 2>/dev/null || true"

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
