package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/xuthus5/mssh/internal/mcp"
)

const (
	mcpToolListSessions  = "mssh_list_sessions"
	mcpToolListMacros    = "mssh_list_macros"
	mcpToolExec          = "mssh_exec"
	mcpToolRunMacro      = "mssh_run_macro"
	mcpCommandPreviewMax = 240
)

func mcpTools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: mcpToolListSessions, Title: "List SSH sessions",
			Description: "List configured MSSH SSH sessions. Use the returned id as session_id for execution tools.",
			InputSchema: mcpSchema(map[string]any{
				"query":     map[string]any{"type": "string", "description": "Optional case-insensitive name, host, tag, or folder filter"},
				"folder_id": map[string]any{"type": "integer", "description": "Optional session folder id filter"},
			}, nil),
			Annotations: &mcp.ToolAnnotation{Title: "List SSH sessions", ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: false},
		},
		{
			Name: mcpToolListMacros, Title: "List macros",
			Description: "List saved MSSH macros grouped by macro group. Local macro file paths are never exposed.",
			InputSchema: mcpSchema(map[string]any{
				"group_id": map[string]any{"type": "integer", "description": "Optional macro group id filter"},
				"query":    map[string]any{"type": "string", "description": "Optional case-insensitive macro name filter"},
			}, nil),
			Annotations: &mcp.ToolAnnotation{Title: "List macros", ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: false},
		},
		{
			Name: mcpToolExec, Title: "Execute SSH command",
			Description: "Execute a non-interactive command on an explicit SSH session. Approval depends on execution mode and command risk. A non-zero exit code is a normal result; do not blindly retry timed_out commands.",
			InputSchema: mcpSchema(map[string]any{
				"session_id":      map[string]any{"type": "integer", "description": "Target session id from mssh_list_sessions"},
				"command":         map[string]any{"type": "string", "description": "Non-interactive shell command"},
				"timeout_seconds": map[string]any{"type": "integer", "description": "Optional timeout bounded by MSSH settings"},
			}, []string{"session_id", "command"}),
			Annotations: &mcp.ToolAnnotation{Title: "Execute SSH command", DestructiveHint: true, OpenWorldHint: true},
		},
		{
			Name: mcpToolRunMacro, Title: "Run macro",
			Description: "Run a saved MSSH macro on an explicit SSH session. File-backed macros are re-read after approval and rejected if changed.",
			InputSchema: mcpSchema(map[string]any{
				"session_id":      map[string]any{"type": "integer", "description": "Target session id from mssh_list_sessions"},
				"macro_id":        map[string]any{"type": "integer", "description": "Macro id from mssh_list_macros"},
				"timeout_seconds": map[string]any{"type": "integer", "description": "Optional timeout bounded by MSSH settings"},
			}, []string{"session_id", "macro_id"}),
			Annotations: &mcp.ToolAnnotation{Title: "Run macro", DestructiveHint: true, OpenWorldHint: true},
		},
	}
}

func mcpSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func (service *MCPService) callTool(ctx context.Context, name string, arguments json.RawMessage) mcp.CallResult {
	switch name {
	case mcpToolListSessions:
		return service.listSessionsTool(arguments)
	case mcpToolListMacros:
		return service.listMacrosTool(arguments)
	case mcpToolExec, mcpToolRunMacro:
		return service.runCommandTool(ctx, name, arguments)
	default:
		return mcp.NewErrorResult("unknown_tool", fmt.Sprintf("unknown MCP tool %s", name))
	}
}
