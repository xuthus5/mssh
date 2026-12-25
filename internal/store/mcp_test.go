package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xuthus5/mssh/internal/model"
)

func TestMCPSettingsRoundTripAndDefaults(t *testing.T) {
	db := setupTestDB(t)
	defaults := model.DefaultMCPServerSettings()
	loaded, found, err := LoadMCPServerSettings(db, defaults)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Equal(t, defaults, loaded)

	defaults.AutoStart = true
	defaults.Port = 9001
	require.NoError(t, SaveMCPServerSettings(db, defaults))
	loaded, found, err = LoadMCPServerSettings(db, model.MCPServerSettings{})
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, defaults, loaded)
}

func TestLoadMCPSettingsRejectsMalformedJSON(t *testing.T) {
	db := setupTestDB(t)
	_, err := db.Exec(`DELETE FROM settings WHERE key = ?`, MCPServerSettingKey)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO settings (key, namespace, value, value_type, version) VALUES (?, ?, ?, 'object', 1)`, MCPServerSettingKey, MCPServerSettingNamespace, `{"port":"bad"}`)
	require.NoError(t, err)
	_, _, err = LoadMCPServerSettings(db, model.DefaultMCPServerSettings())
	assert.ErrorContains(t, err, "decode MCP server settings")
}

func TestLoadLegacyAIMCPPort(t *testing.T) {
	db := setupTestDB(t)
	port, found, err := LoadLegacyAIMCPPort(db)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Zero(t, port)

	_, err = db.Exec(`INSERT INTO ai_settings (id, interaction_json, search_json, security_json) VALUES (1, '{"mcp":{"port":9911}}', '{}', '{}')`)
	require.NoError(t, err)
	port, found, err = LoadLegacyAIMCPPort(db)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, 9911, port)
}

func TestLoadLegacyAIMCPPortRejectsMalformedInteraction(t *testing.T) {
	db := setupTestDB(t)
	_, err := db.Exec(`INSERT INTO ai_settings (id, interaction_json, search_json, security_json) VALUES (1, '{', '{}', '{}')`)
	require.NoError(t, err)
	_, _, err = LoadLegacyAIMCPPort(db)
	assert.ErrorContains(t, err, "decode legacy AI MCP settings")
}
