package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

func ServeHTTP(handler Handler, writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !handler.Authorized(request) {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.MaxRequestBytes())
	decoder := json.NewDecoder(request.Body)
	var message Request
	if err := decoder.Decode(&message); err != nil {
		writeResponse(writer, Response{JSONRPC: "2.0", Error: &Error{Code: codeParseError, Message: "invalid JSON-RPC request"}})
		return
	}
	if err := ensureEOF(decoder); err != nil {
		writeResponse(writer, Response{JSONRPC: "2.0", Error: &Error{Code: codeInvalidRequest, Message: "invalid JSON-RPC request"}})
		return
	}
	if message.JSONRPC != "2.0" || message.Method == "" {
		writeResponse(writer, Response{JSONRPC: "2.0", ID: message.ID, Error: &Error{Code: codeInvalidRequest, Message: "invalid JSON-RPC request"}})
		return
	}
	if len(message.ID) == 0 {
		writer.WriteHeader(http.StatusAccepted)
		return
	}
	response := dispatch(handler, request, message)
	response.JSONRPC = "2.0"
	response.ID = message.ID
	writeResponse(writer, response)
}

func dispatch(handler Handler, request *http.Request, message Request) Response {
	switch message.Method {
	case "initialize":
		result, err := initializeResult(handler, message.Params)
		return responseWithError(result, err)
	case "ping":
		return Response{Result: map[string]any{}}
	case "tools/list":
		return Response{Result: map[string]any{"tools": handler.Tools()}}
	case "tools/call":
		return callTool(handler, request, message.Params)
	default:
		return Response{Error: &Error{Code: codeMethodNotFound, Message: "method not found"}}
	}
}

func initializeResult(handler Handler, raw json.RawMessage) (map[string]any, error) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, &Error{Code: codeInvalidParams, Message: "invalid initialize parameters"}
		}
	}
	version := DefaultProtocolVersion
	if _, ok := supportedProtocolVersions[params.ProtocolVersion]; ok {
		version = params.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      handler.ServerInfo(),
		"instructions":    handler.Instructions(),
	}, nil
}

func callTool(handler Handler, request *http.Request, raw json.RawMessage) Response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &params) != nil || params.Name == "" {
		return Response{Error: &Error{Code: codeInvalidParams, Message: "invalid tool parameters"}}
	}
	if params.Arguments == nil {
		params.Arguments = json.RawMessage(`{}`)
	}
	result := handler.CallTool(request.Context(), params.Name, params.Arguments)
	return Response{Result: result}
}

func responseWithError(result map[string]any, err error) Response {
	if err == nil {
		return Response{Result: result}
	}
	var rpcError *Error
	if errors.As(err, &rpcError) {
		return Response{Error: rpcError}
	}
	return Response{Error: &Error{Code: codeInvalidParams, Message: err.Error()}}
}

func ensureEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

func writeResponse(writer http.ResponseWriter, response Response) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(writer).Encode(response); err != nil {
		http.Error(writer, "write MCP response failed", http.StatusInternalServerError)
	}
}
