# Frontend Performance Notes (P1)

## Virtualization
- Session tree: `VirtualList` + `buildVisibleSessionTreeNodes` (FE-PERF-001)
- Remote file list: `FileListView` virtual window (FE-PERF-002)
- Command history: fixed-row virtual window (FE-PERF-003)

### Sampling method
- Dataset: synthetic 1,000 sessions / 1,200 files / 2,000 history rows in unit helpers
- Tooling: Vitest pure helpers (`computeVirtualWindow`, tree flatten) + component render smoke
- Expectation: only O(viewport + overscan) nodes mounted; no full-list DOM

## Inactive terminal soft-throttle (FE-PERF-004)
- Keep `terminal:output` → `term.write` path (no backlog on resume)
- Inactive: `cursorBlink=false` + blur; Active: restore blink + existing fit/resize recovery (`useTerminalActivation`)
- High-rate output additionally uses lossless PTY backpressure; xterm parsing backlog pauses the matching backend reader at 256 KiB and resumes at 64 KiB.

## Status bar (FE-PERF-006/007)
- Clock and SystemInfo isolated into child components with own store/visibility subscriptions
- SystemInfo polling stops when tab hidden or terminal not connected

## Bundle
- Terminal/SFTP/Playback remain lazy via `TerminalLayers` dynamic import (FE-PERF-010)

## Output coalescing and lossless flow control

- Inactive terminals batch `term.write` via `TerminalOutputCoalescer` (default 32ms / 64KiB).
- Active terminals still pass through immediately; switching active flushes pending batches.
- `TerminalOutputFlowControl` serializes xterm writes, acknowledges parsed batches, and requests backend pause/resume at the high/low watermarks.
- Data remains lossless and ordered; terminal dispose, PTY exit, and LRU eviction release any paused reader. Guardian tests: `terminalOutputCoalescer.test.ts`, `terminalOutputFlowControl.test.ts`, `terminalOutputRuntime.flow.test.ts`.

## Terminal input batching

- Rapid printable input is coalesced per terminal in an 8ms window before sending a `terminal_input` frame.
- Enter, newline, and common control/escape bytes flush immediately; batches are capped at 16KiB.
- Oversized input is split into UTF-8-safe frames of at most 128KiB, below the unified IPC WebSocket frame limit even after JSON escaping, and frames are sent sequentially to preserve order.
- The batcher flushes pending input during terminal disposal so the unified IPC channel remains ordered without one RPC per character.
- A rejected terminal write is logged once but does not change connection state; backend `session:state` events and attach failures remain authoritative for reconnect UI.

## Unified desktop IPC

- The authenticated `UnifiedIPCTransport` is available behind `MSSH_ENABLE_UNIFIED_IPC=1`; the installed default keeps the official Wails transport until cross-platform soak testing completes.
- Calls queue briefly during startup/reconnect and fail with a bounded timeout instead of silently falling back to a second protocol.
- RPC responses and control events take priority over bulk terminal output in the ordered writer. Event dispatch does not block the SSH transport; sustained output remains governed by backend batching and frontend PTY pause/resume.

## File tree

- `FileTreeView` virtualizes when flattened visible nodes > 80.

## Session tree scroll-into-view

- Keyboard focus target (`aria-activedescendant`) scrolls into view with `block: 'nearest'`.
- Keeps virtualized/long lists usable without changing selection model.

## Macro execute path

- Macros workspace executes against the active connected terminal via `MacroService.Execute`.
- Guardian: `WorkspaceContent.test.tsx` (no terminal / disconnected / success / failure).

## Sampling notes (synthetic)

| Surface | Dataset | Observation method | Expected |
| --- | --- | --- | --- |
| Session tree | 1k visible nodes | VirtualList + unit helpers | O(viewport) DOM |
| File list | 1.2k files | FileListView window | O(viewport) DOM |
| File tree | >80 flat nodes | VirtualList threshold | O(viewport) DOM |
| Command history | 2k rows | fixed-row window | O(viewport) DOM |
| Terminal output | high-rate inactive/active tab | Coalescer + flow control (256/64 KiB) | bounded, ordered, lossless writes; backend reader pauses at high water |

Real device profiling (CPU long-task / FPS) remains optional product polish, not a correctness gate.

## Coalescer metrics

- `TerminalOutputCoalescer.getMetrics()` exposes push/pass-through/flush counters for tests and future debug UI.
- Active tabs still pass through immediately (`passThrough*`); inactive tabs accumulate `flushedBatches`.
