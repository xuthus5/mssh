# Unified IPC Architecture

## Decision

MSSH provides one authenticated, loopback-only WebSocket transport for unified desktop communication. It is currently enabled by the explicit `MSSH_ENABLE_UNIFIED_IPC=1` rollout flag; the default installed build keeps Wails' official HTTP/ExecJS path as a compatibility fallback until the new transport completes cross-platform soak testing.

- Wails generated method calls use `type: call` frames and correlated responses.
- Interactive xterm input uses `type: terminal_input` frames and reaches `TerminalService.Write` directly, bypassing Wails reflection while staying on the same channel.
- Wails custom events use `type: event` frames on the same connection.
- The frontend keeps `Events.On` and generated bindings unchanged; the transport dispatches received events through `window._wails.dispatchWailsEvent`.
- When unified IPC is enabled, HTTP runtime fallback and Wails `ExecJS` event delivery are not used for runtime calls/events. When it is disabled or unavailable, the official Wails path remains authoritative.

The loopback socket is an adapter around the native webview networking stack. It avoids per-call HTTP connection setup while remaining available on Linux, macOS and Windows, where browser JavaScript cannot open Unix-domain sockets or named pipes directly.

## Competitor Comparison

| Product / pattern | Calls | Events / stream | Main tradeoff |
| --- | --- | --- | --- |
| Wails default desktop runtime | HTTP fetch | native `ExecJS` event bridge | mature compatibility, but two paths and higher call overhead |
| Electron | Chromium IPC / MessagePort | IPC messages and streams | strong primitives, larger runtime footprint |
| VS Code desktop | Electron IPC plus dedicated extension/message channels | multiplexed protocol streams | high throughput, complex host/runtime boundary |
| Termius / native SSH clients | native process or socket channels | native event loop | best latency, not directly reusable from a webview |
| MSSH unified IPC | authenticated loopback WebSocket | same multiplexed message channel | small cross-platform adapter with one protocol |

## Protocol

Control messages are JSON and remain compatible with Wails `RuntimeRequest` semantics:

```json
{"type":"call","id":"...","object":1,"method":2,"args":null,"windowName":"main","clientId":"..."}
{"id":"...","ok":true,"type":"json","data":"{...}"}
{"type":"terminal_input","id":"...","terminalID":"...","data":"ls\\r"}
{"type":"event","event":{"name":"session:state","data":{"...":"..."}}}
```

The transport URL contains a per-process random token. The server binds only to `127.0.0.1`, validates the token using constant-time comparison, and closes all clients during application shutdown.

## Reliability Rules

- Calls issued before connection establishment are bounded by a 15-second timeout.
- Calls already sent when the socket closes are rejected rather than replayed, avoiding duplicate side effects.
- The client reconnects with exponential backoff after an unexpected disconnect.
- A reconnect notification causes mounted terminal panes to re-attach and release any stale output pause state.
- Outbound frames share one writer with priority order: RPC responses, control events such as `session:state`, then bulk `terminal:output` events. FIFO order is preserved within each class so an output flood cannot delay RPC or connection-state recovery.
- Control events and terminal output use separate queues. Terminal output remains ordered by its sequence field, while state and error events can overtake queued output.
- Both event queues are bounded by item count and byte budget. A slow client that exceeds either limit is disconnected instead of allowing unbounded memory growth; the frontend reconnects and re-attaches mounted terminals.
- A full RPC queue drops the current response instead of closing the WebSocket. The frontend times out that call, while terminal input and the IPC connection remain available for recovery.
- Terminal output remains lossless through the existing terminal output flow-control and attach/recovery logic; binary terminal frames are a follow-up optimization after protocol metrics confirm JSON encoding is a bottleneck.

## Migration Boundary

Generated Wails bindings and application-level event subscriptions remain stable. Only the transport adapter and bootstrap path change, which keeps service contracts and user workflows intact while allowing protocol evolution behind one boundary.
