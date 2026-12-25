package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/xuthus5/mssh/internal/model"
)

const (
	MCPServerSettingKey       = "mcp_server.config"
	MCPServerSettingNamespace = "mcp_server"
)

func LoadMCPServerSettings(db *sql.DB, defaults model.MCPServerSettings) (model.MCPServerSettings, bool, error) {
	setting, err := GetSettingEntry(db, MCPServerSettingKey)
	if err != nil {
		return model.MCPServerSettings{}, false, err
	}
	if setting == nil {
		return defaults, false, nil
	}
	var settings model.MCPServerSettings
	if err := json.Unmarshal([]byte(setting.Value), &settings); err != nil {
		return model.MCPServerSettings{}, false, fmt.Errorf("decode MCP server settings: %w", err)
	}
	return settings, true, nil
}

func SaveMCPServerSettings(db *sql.DB, settings model.MCPServerSettings) error {
	encoded, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode MCP server settings: %w", err)
	}
	return SetSettings(db, []model.Setting{{
		Key:       MCPServerSettingKey,
		Namespace: MCPServerSettingNamespace,
		Value:     string(encoded),
		ValueType: "object",
		Version:   1,
	}})
}

func LoadLegacyAIMCPPort(db *sql.DB) (int, bool, error) {
	var raw string
	err := db.QueryRow("SELECT interaction_json FROM ai_settings WHERE id = 1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("load legacy AI MCP settings: %w", err)
	}
	var interaction struct {
		MCP *struct {
			Port int `json:"port"`
		} `json:"mcp"`
	}
	if err := json.Unmarshal([]byte(raw), &interaction); err != nil {
		return 0, false, fmt.Errorf("decode legacy AI MCP settings: %w", err)
	}
	if interaction.MCP == nil {
		return 0, false, nil
	}
	return interaction.MCP.Port, true, nil
}
