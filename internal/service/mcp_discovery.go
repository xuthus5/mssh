package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xuthus5/mssh/internal/mcp"
	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

type sessionListArguments struct {
	Query    string `json:"query"`
	FolderID *int64 `json:"folder_id"`
}

func (service *MCPService) listSessionsTool(raw json.RawMessage) mcp.CallResult {
	var input sessionListArguments
	if err := decodeMCPArguments(raw, &input); err != nil {
		return mcp.NewErrorResult("invalid_arguments", err.Error())
	}
	if input.FolderID != nil && *input.FolderID <= 0 {
		return mcp.NewErrorResult("invalid_arguments", "folder_id must be positive")
	}
	sessions, folders, err := service.loadSessionMetadata()
	if err != nil {
		return mcp.NewErrorResult("list_sessions_failed", err.Error())
	}
	folderNames := folderNameMap(folders)
	connected := service.connectedSessionIDs()
	query := strings.ToLower(strings.TrimSpace(input.Query))
	summaries := make([]model.MCPSessionSummary, 0, len(sessions))
	for _, session := range sessions {
		if sessionListMatches(session, input.FolderID, query, folderNames) {
			summaries = append(summaries, sessionSummary(session, folderNames, connected))
		}
	}
	return mcp.NewTextResult(summaries, false)
}

func (service *MCPService) loadSessionMetadata() ([]model.Session, []model.SessionFolder, error) {
	sessions, err := store.ListSessions(service.db, nil)
	if err != nil {
		return nil, nil, err
	}
	folders, err := store.ListFolders(service.db)
	if err != nil {
		return nil, nil, err
	}
	return sessions, folders, nil
}

func folderNameMap(folders []model.SessionFolder) map[int64]string {
	result := make(map[int64]string, len(folders))
	for _, folder := range folders {
		result[folder.ID] = folder.Name
	}
	return result
}

func sessionListMatches(session model.Session, folderID *int64, query string, folders map[int64]string) bool {
	if folderID != nil && (session.FolderID == nil || *session.FolderID != *folderID) {
		return false
	}
	if query == "" {
		return true
	}
	fields := []string{session.Name, session.Host, session.Username}
	if session.FolderID != nil {
		fields = append(fields, folders[*session.FolderID])
	}
	for _, tag := range session.Tags {
		fields = append(fields, tag.Name)
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func sessionSummary(session model.Session, folders map[int64]string, connected map[int64]struct{}) model.MCPSessionSummary {
	tags := make([]string, 0, len(session.Tags))
	for _, tag := range session.Tags {
		tags = append(tags, tag.Name)
	}
	summary := model.MCPSessionSummary{
		ID: session.ID, Name: session.Name, Host: session.Host, Port: session.Port,
		Username: session.Username, FolderID: session.FolderID, Tags: tags,
	}
	if session.FolderID != nil {
		summary.FolderName = folders[*session.FolderID]
	}
	_, summary.Connected = connected[session.ID]
	return summary
}

type macroListArguments struct {
	GroupID *int64 `json:"group_id"`
	Query   string `json:"query"`
}

func (service *MCPService) listMacrosTool(raw json.RawMessage) mcp.CallResult {
	var input macroListArguments
	if err := decodeMCPArguments(raw, &input); err != nil {
		return mcp.NewErrorResult("invalid_arguments", err.Error())
	}
	if input.GroupID != nil && *input.GroupID <= 0 {
		return mcp.NewErrorResult("invalid_arguments", "group_id must be positive")
	}
	groups, macros, err := service.loadMacroMetadata()
	if err != nil {
		return mcp.NewErrorResult("list_macros_failed", err.Error())
	}
	result := groupMacroSummaries(groups, macros, input)
	return mcp.NewTextResult(result, false)
}

func (service *MCPService) loadMacroMetadata() ([]model.MacroGroup, []model.Macro, error) {
	groups, err := store.ListMacroGroups(service.db)
	if err != nil {
		return nil, nil, err
	}
	macros, err := store.ListMacros(service.db)
	if err != nil {
		return nil, nil, err
	}
	return groups, macros, nil
}

func groupMacroSummaries(groups []model.MacroGroup, macros []model.Macro, input macroListArguments) []model.MCPMacroGroup {
	query := strings.ToLower(strings.TrimSpace(input.Query))
	result := make([]model.MCPMacroGroup, 0, len(groups))
	for _, group := range groups {
		if input.GroupID != nil && group.ID != *input.GroupID {
			continue
		}
		item := model.MCPMacroGroup{ID: group.ID, Name: group.Name, Macros: []model.MCPMacro{}}
		for _, macro := range macros {
			if macro.GroupID != group.ID || (query != "" && !strings.Contains(strings.ToLower(macro.Name), query)) {
				continue
			}
			item.Macros = append(item.Macros, macroSummary(macro))
		}
		result = append(result, item)
	}
	return result
}

func macroSummary(macro model.Macro) model.MCPMacro {
	fileBacked := strings.TrimSpace(macro.FilePath) != ""
	previewSource := macro.Command
	if fileBacked {
		previewSource = "file: " + macro.Name
	}
	return model.MCPMacro{
		ID: macro.ID, Name: macro.Name, Shortcut: macro.Shortcut,
		CommandPreview: commandPreview(previewSource, nil), FileBacked: fileBacked,
	}
}

func decodeMCPArguments(raw json.RawMessage, output any) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}
	return nil
}

func (service *MCPService) connectedSessionIDs() map[int64]struct{} {
	result := make(map[int64]struct{})
	if service.sessions == nil {
		return result
	}
	service.sessions.mu.RLock()
	defer service.sessions.mu.RUnlock()
	for _, connection := range service.sessions.conns {
		if mcpConnectionAlive(connection.wrapper) {
			result[connection.sessionID] = struct{}{}
		}
	}
	return result
}
