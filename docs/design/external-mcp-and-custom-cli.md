# 通用 MCP 服务器与自定义 CLI 设计

## 1. 目标

MSSH 提供独立于 AI 配置的通用 MCP 服务器，让任一支持 HTTP MCP 的 AI Agent 可以发现并操作 MSSH 资源：

- 列出已配置会话及分组信息，通过显式 `session_id` 执行非交互式 SSH 命令。
- 列出宏分组与宏，并通过显式 `session_id` 执行宏。
- 支持多个客户端并发访问不同会话，同会话命令串行执行。
- 通过执行模式与风险分级控制审批，不在服务端绑定单个会话。
- 保持仅监听 `127.0.0.1`、Bearer Token 鉴权、统一审批与审计的安全基线。

MSSH 内置 Agent、自定义 CLI 和普通 AI 任务仍使用 `AIService`；MCP 服务器拥有独立服务、设置和生命周期。

## 2. 服务与存储

### 2.1 独立设置

MCP 配置不写入 `ai_settings`，而是保存到通用设置键 `mcp_server.config`：

```go
type MCPServerSettings struct {
    Port                  int              `json:"port"`                    // 默认 8765，范围 1-65535
    AutoStart             bool             `json:"auto_start"`              // 默认 false
    ExecutionMode         MCPExecutionMode `json:"execution_mode"`          // 默认 read_write
    CommandTimeoutSeconds int              `json:"command_timeout_seconds"` // 默认 60，范围 1-300
    MaxOutputBytes        int              `json:"max_output_bytes"`        // 默认 65536，范围 1024-4194304
}
```

- 旧版 `ai_settings.interaction_json` 中的 MCP 端口只在首次初始化时迁移。
- 旧令牌 `mssh.ai/agent-mcp` 会迁移到独立钥匙串项 `mssh.mcp/server-token`。
- 默认端口 8765；端口被占用时启动失败，不自动改用随机端口。
- 自动启动失败会记录状态错误，但不阻断应用启动。

### 2.2 服务 API

`MCPService` 对前端暴露：

```go
GetStatus() (MCPServerStatus, error)
GetServerConfig() (MCPServerStatus, error) // 不返回 Token
UpdateSettings(MCPServerInput) (MCPServerStatus, error)
Start() (MCPServerStatus, error)
Stop() error
RegenerateToken() (MCPServerStatus, error)
ListPendingApprovals() []ExecutionApprovalRequest
ResolveApproval(id string, approved bool) error
```

旧的 `AIService` MCP 方法及 `AIMCPServer*` 类型已移除，不保留兼容层。生成绑定由 `wails3 generate bindings` 维护。

## 3. MCP 协议与工具

端点固定为 `http://127.0.0.1:<port>/mcp`，使用 JSON-RPC 2.0 over Streamable HTTP，支持 `initialize`、`tools/list`、`tools/call` 与协议版本协商。通知请求返回 `202`，其余结果返回 JSON；鉴权头为 `Authorization: Bearer <token>`。

工具集：

| 工具 | 作用 | 必填参数 |
| --- | --- | --- |
| `mssh_list_sessions` | 返回会话摘要、分组与连接状态，支持 query/folder 过滤 | 无 |
| `mssh_list_macros` | 按分组返回宏摘要，不暴露本地文件路径 | 无 |
| `mssh_exec` | 在指定会话执行非交互命令 | `session_id`, `command` |
| `mssh_run_macro` | 在指定会话执行整段宏命令 | `session_id`, `macro_id` |

工具返回结构化 JSON（`structuredContent`）及文本镜像。命令非零退出码作为正常结果返回，由 `exit_code` 表示；超时由 `timed_out` 表示。输出按配置字节数截断，并执行脱敏与 UTF-8 修复。

## 4. 执行模式与风险分级

风险级别由低到高：

| 级别 | 含义 | 示例 |
| --- | --- | --- |
| `l0_read_only` | 明确只读 | `ls`、`cat`、`docker ps`、`journalctl` |
| `l1_write` | 普通写入/变更 | 文件写入、常规修改命令 |
| `l2_high` | 高风险变更 | 权限、服务、包管理、删除类操作 |
| `l3_critical` | 极高风险或自定义禁止规则 | 破坏性系统命令、命中用户 deny pattern |

执行模式策略矩阵：

| 模式 | L0 | L1 | L2 | L3 |
| --- | --- | --- | --- | --- |
| `read_only` | 放行 | 拒绝 | 拒绝 | 拒绝 |
| `read_write`（默认） | 放行 | 审批 | 审批 | 审批 |
| `read_write_auto` | 放行 | 放行 | 审批 | 审批 |
| `yolo` | 放行 | 放行 | 放行 | 放行 |

策略在启动时预编译正则；复合命令按最高风险级别评估；`find -delete` 等伪装成只读的命令会归入变更风险。AI Agent 内置审批复用同一风险分级模型。

## 5. 审批流与并发控制

- MCP 写操作通过中性的 `ExecutionApprovalCoordinator` 发出：
  - `execution:approval-requested`
  - `execution:approval-resolved`
- 请求包含来源、工具、会话、风险级别、命令预览、摘要与过期时间；默认等待 120 秒。
- 超时、拒绝、取消、重复决议与迟到决议均按 fail-closed 处理，且只允许一个决议胜出。
- MCP 审批在统一任务中心展示；L3 使用高危警告按钮。AI 任务待审批步骤也会进入同一视图，并可在重启后从任务状态恢复。
- 宏文件在批准后会重新读取并校验摘要；文件在执行前被修改时拒绝执行。
- 每个会话一个 SSH 连接和串行命令通道；不同会话可并行。全局最多 8 个并发命令；连接缓存最多保留 16 个空闲会话，空闲 5 分钟自动回收，容量不足时优先淘汰最久未使用连接。连接失效、超时或服务停止后立即清理，下一次调用按需重建。
- 服务停止时取消全部待审批请求并关闭连接。
- 本地 AI CLI 读取异常时终止整个子进程组/Windows Job Object，并显式等待退出；临时 MCP HTTP 服务停止时取消在途请求并等待 Serve goroutine 退出。

## 6. 前端设置与客户端接入

设置窗口新增独立的“MCP 服务器”页签，与 AI 设置分离，包含：

- 运行状态、默认端口与锁端口规则。
- 自动启动、执行模式、命令超时、最大输出。
- 启动/停止、Token 显示切换、复制、轮换。
- 通用客户端配置片段（`mcpServers.mssh`，含 URL 与 Authorization 头）。
- YOLO 模式保存/启动前二次确认。

示例：

```json
{
  "mcpServers": {
    "mssh": {
      "url": "http://127.0.0.1:8765/mcp",
      "headers": {
        "Authorization": "Bearer <MCP_TOKEN>"
      }
    }
  }
}
```

## 7. 安全边界

- 仅支持 `127.0.0.1` 监听，不提供远程绑定。
- Token 存 OS 钥匙串，不写入普通设置文件；状态查询可按用户操作展示或复制。
- MCP 配置不会暴露宏本地文件路径，命令预览会按 AI 脱敏规则处理。
- 请求体大小、命令超时、输出大小与并发数量均有限制。
- YOLO 是显式高风险模式，需要通过界面二次确认；不设置隐式默认值。

## 8. 测试范围

- HTTP 协议：鉴权、方法限制、JSON-RPC 错误、协议版本协商、通知 `202`、请求体上限。
- 策略：四种执行模式 × 四级风险的完整矩阵及代表性命令分类。
- 服务：默认 8765、旧设置/Token 迁移、端口占用、设置校验、Token 轮换、生命周期与自动启动失败。
- 审批：允许、拒绝、超时、取消、重复/迟到决议与上下文取消。
- 发现与执行：多会话列表、宏列表脱敏、文件宏摘要变化拒绝、只读拒绝、自动/YOLO 模式、HTTP handler。
- 执行器：真实 SSH 测试服务器、同会话串行、跨会话并发、连接复用、输出截断、超时、非零退出码与关闭后拒绝。
- 前端：独立设置页、Token 隐藏/复制/轮换、YOLO 二次确认、统一审批来源与 L3 提示。
- e2e：通过真实 MCP HTTP 调用完成会话发现、命令执行与宏列表查询。
