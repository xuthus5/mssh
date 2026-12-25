package mcp

import (
	"context"
	"encoding/json"
	"net/http"
)

const DefaultProtocolVersion = "2025-03-26"

var supportedProtocolVersions = map[string]struct{}{
	"2024-11-05": {},
	"2025-03-26": {},
	"2025-06-18": {},
	"2025-11-25": {},
}

type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations *ToolAnnotation `json:"annotations,omitempty"`
}

type ToolAnnotation struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

type CallResult struct {
	Content           []TextContent `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Handler interface {
	Authorized(request *http.Request) bool
	MaxRequestBytes() int64
	ServerInfo() map[string]any
	Instructions() string
	Tools() []Tool
	CallTool(ctx context.Context, name string, arguments json.RawMessage) CallResult
}

func NewTextResult(value any, isError bool) CallResult {
	encoded, err := json.Marshal(value)
	if err != nil {
		encoded = []byte(`{"error":"encode tool result failed"}`)
		isError = true
	}
	return CallResult{
		Content:           []TextContent{{Type: "text", Text: string(encoded)}},
		StructuredContent: value,
		IsError:           isError,
	}
}

func NewErrorResult(code, message string) CallResult {
	return NewTextResult(map[string]any{"error": map[string]string{"code": code, "message": message}}, true)
}
