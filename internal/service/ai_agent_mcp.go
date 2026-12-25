package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"

	"github.com/xuthus5/mssh/internal/mcp"
)

const (
	aiAgentMCPServerName      = "mssh-agent"
	aiAgentMCPProtocolVersion = mcp.DefaultProtocolVersion
)

func (bridge *aiAgentMCPBridge) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	mcp.ServeHTTP(bridge, writer, request)
}

func (bridge *aiAgentMCPBridge) Authorized(request *http.Request) bool {
	expected := "Bearer " + bridge.token
	return len(bridge.token) > 0 && subtle.ConstantTimeCompare([]byte(request.Header.Get("Authorization")), []byte(expected)) == 1
}

func (bridge *aiAgentMCPBridge) MaxRequestBytes() int64 {
	size := bridge.security.MaxOutputBytes
	if size <= 0 {
		size = defaultAISettings().Security.MaxOutputBytes
	}
	return int64(size)
}

func (bridge *aiAgentMCPBridge) ServerInfo() map[string]any {
	return map[string]any{"name": aiAgentMCPServerName, "version": "1"}
}

func (bridge *aiAgentMCPBridge) Instructions() string {
	return "Use the mssh task-bound tools for this AI agent task. Call task.finish when the task is complete."
}

func (bridge *aiAgentMCPBridge) Tools() []mcp.Tool {
	return aiAgentMCPTools()
}

func (bridge *aiAgentMCPBridge) CallTool(ctx context.Context, name string, arguments json.RawMessage) mcp.CallResult {
	if !bridge.beginMCPToolCall(ctx) {
		return mcp.NewErrorResult("task_cancelled", "task was cancelled")
	}
	defer bridge.endMCPToolCall()
	if stepErr := bridge.reserveToolStep(); stepErr != nil {
		return mcp.NewErrorResult(stepErr.code, stepErr.message)
	}
	bridge.mu.Lock()
	sequence := bridge.sequence
	bridge.mu.Unlock()
	action := aiAgentAction{Tool: name, Arguments: arguments, Reason: "本机 Agent CLI 工具调用"}
	result, finished, err := bridge.service.performAIAgentAction(bridge.actionContext(), bridge.task.ID, sequence, action, bridge.execution, bridge.connection, bridge.security)
	if err != nil {
		return mcp.NewErrorResult("tool_execution_failed", "error: "+err.Error())
	}
	if finished {
		bridge.mu.Lock()
		bridge.result, bridge.finished = result, true
		bridge.mu.Unlock()
	}
	return mcp.NewTextResult(result, false)
}

type mcpBridgeError struct {
	code    string
	message string
}

func (bridge *aiAgentMCPBridge) reserveToolStep() *mcpBridgeError {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if bridge.finished {
		return &mcpBridgeError{code: "task_finished", message: "task already finished"}
	}
	if bridge.sequence >= bridge.security.MaxPlanSteps {
		return &mcpBridgeError{code: "max_steps", message: "task reached its maximum step count"}
	}
	bridge.sequence++
	return nil
}

func (bridge *aiAgentMCPBridge) beginMCPToolCall(ctx context.Context) bool {
	bridge.mu.Lock()
	if bridge.callGate == nil {
		bridge.callGate = make(chan struct{}, 1)
		bridge.callGate <- struct{}{}
	}
	gate := bridge.callGate
	done := bridge.execution.done
	bridge.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-done:
		return false
	case <-gate:
	}
	select {
	case <-done:
		gate <- struct{}{}
		return false
	default:
		return true
	}
}

func (bridge *aiAgentMCPBridge) endMCPToolCall() {
	bridge.callGate <- struct{}{}
}

func (bridge *aiAgentMCPBridge) actionContext() context.Context {
	if bridge.taskCtx != nil {
		return bridge.taskCtx
	}
	return context.Background()
}

func aiAgentMCPTools() []mcp.Tool {
	return []mcp.Tool{
		aiAgentMCPTool("ssh.exec", "在任务绑定的远程主机执行非交互 POSIX 命令", map[string]any{"command": map[string]string{"type": "string"}}, []string{"command"}),
		aiAgentPathMCPTool("ssh.list_dir", "列出远程目录"),
		aiAgentPathMCPTool("ssh.stat", "读取远程路径元数据"),
		aiAgentPathMCPTool("ssh.read_file", "读取远程文件"),
		aiAgentMCPTool("ssh.write_file", "原子写入远程文件，需要用户审批", map[string]any{"path": map[string]string{"type": "string"}, "content": map[string]string{"type": "string"}}, []string{"path", "content"}),
		aiAgentMCPTool("task.finish", "提交最终任务结果", map[string]any{"result": map[string]string{"type": "string"}}, []string{"result"}),
	}
}

func aiAgentPathMCPTool(name, description string) mcp.Tool {
	return aiAgentMCPTool(name, description, map[string]any{"path": map[string]string{"type": "string"}}, []string{"path"})
}

func aiAgentMCPTool(name, description string, properties map[string]any, required []string) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: description,
		InputSchema: map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false},
	}
}
