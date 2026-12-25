# MSSH — Secure Shell 客户端与会话管理器

[![CI](https://github.com/xuthus5/mssh/actions/workflows/ci.yml/badge.svg)](https://github.com/xuthus5/mssh/actions/workflows/ci.yml)
[![Release](https://github.com/xuthus5/mssh/actions/workflows/release.yml/badge.svg)](https://github.com/xuthus5/mssh/actions/workflows/release.yml)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

MSSH 是面向多主机、多终端、多重复操作场景的跨平台 SSH 工作台。它把会话管理、终端操作、文件传输、自动化、录制回放和 AI 辅助任务放在同一个桌面应用中，技术栈为 Go + Wails v3 + React。

> [English](README.md)

---

## 演示

![light](./screenshots/light.png)
![dark](./screenshots/dark.png)

## 产品定位

MSSH 的设计前提是：一次 SSH 连接不只是一个 Shell。真正可用的 SSH 客户端还需要管理会话资产、保留终端上下文、处理断线恢复，并让重复操作更安全。

它覆盖完整工作链路：

1. 管理主机、分组、标签、环境、项目、隧道、密钥和宏
2. 打开 SSH、本地 Shell 或串口终端
3. 分屏、搜索、复制、重连和录制终端操作
4. 使用 SFTP 传输文件并跟踪传输进度
5. 通过宏和批量操作执行重复任务
6. 在需要远程操作代理时，使用原生 AI 任务或本地 CLI 桥接

### 适用场景

MSSH 适合需要在本地桌面集中管理远程机器的工作流：

- 开发者需要频繁切换项目主机、本地 Shell、隧道和文件传输
- SRE / 运维人员需要可搜索的会话、宏、审计记录和断线恢复
- 团队希望敏感数据本地加密保存，并在自动化或 AI 辅助修改前显式审批

MSSH 不是集群编排平台。它聚焦已保存 SSH 会话和终端中心化操作，每个任务绑定到具体会话，并拥有独立连接生命周期。

桌面端提供经过认证的统一本地 IPC 通道用于灰度验证；默认安装包暂时保留 Wails 兼容通信路径，待跨平台稳定性验证完成后再切换。终端输入已按批次发送，避免每个字符触发一次 RPC。

---

## 核心能力

### 终端工作台

- 持久化顶层终端标签页，支持右键重命名临时标题
- 递归分屏，分屏窗格可独立重连
- 终端标签右键关闭、关闭全部，可选关闭前确认
- 历史命令预测补全：输入前缀或整条命令时按最近执行排序给出候选，Shift+Tab 采纳，Tab 保留给 Shell
- 终端输出搜索，支持文本与正则模式
- 会话录制回放
- OpenSSH 兼容 SSH keepalive，默认 60 秒、最小 5 秒，结合入站流量判断链路存活，仅在连续失败且无流量后触发重连
- 可选 Shell 空闲保护会在连接时自动注入 `export TMOUT=0`，尝试关闭远端空闲登出，且不会写入会话启动命令
- 本地 Shell 终端，覆盖本机操作流程
- 系统监控基于纯 SSH 的版本化远端时钟快照，展示采集告警、网卡与挂载点明细、Linux 进程瞬时 CPU、监听端口及对应进程，并统一管理 Docker、Podman、containerd 容器，支持复制容器运行命令

### 会话与资产管理

- 集中的会话目录，支持分组、环境、项目和标签
- 会话搜索、快速连接、资产详情面板
- 会话可配置登录后自动执行的启动命令，支持多行命令
- 会话右键菜单：连接、编辑、复制会话、快速重命名、复制账号密码、删除
- 分组右键菜单：在该分组中新建会话，归属分组自动预选为该分组
- CSV 导入/导出，支持 MSSH、PuTTY、SecureCRT、MobaXterm 格式
- 对选中会话执行批量更新、删除和宏操作

### 文件传输

- SFTP 文件浏览器，支持列表/树形视图、多选上传，以及右键菜单（下载、重命名、删除、新建文件、新建文件夹）
- 隐藏文件过滤和系统原生文件选择器；取消选择视为无操作，不再报错
- OSC 7 目录跟随，可选安装 Bash/Zsh 启动脚本实现自动跟随
- 传输中心展示进度、预计剩余时间、重试、历史和取消；上传完成后所属目录会自动刷新

### 自动化

- 支持多行命令和本地脚本文件的宏模板，用于重复任务
- SSH 密钥生成与管理
- 本地、远程和动态端口转发
- 会话录制与回放

### 云同步与备份

- 加密 `.msshbackup` 导出与导入
- 新设备可直接从加密云端备份恢复，并安装备份设备的 Vault
- GitHub Gist（OAuth Device Flow，保留手动 Token 回退）、WebDAV、AWS S3 同步提供商
- 支持 MinIO、Ceph 等 S3 兼容服务的 path-style 访问
- 本地版本历史与同步操作记录

### AI 任务

- 使用已配置 OpenAI 兼容提供商运行原生 API 任务
- 通过 MSSH MCP 桥接本地 Claude Code、OpenCode 或 Codex（Codex 需显式开启弱隔离选项）
- 手动录入自定义 CLI（命令、参数、环境变量、Prompt 传递方式），并用 `{mcp_url}`/`{token}`/`{workdir}`/`{prompt}` 占位符注入 MSSH MCP 端点
- 独立 MCP 服务器设置：仅监听本机、Token 鉴权的 HTTP MCP（默认 `127.0.0.1:8765/mcp`），支持多会话发现、宏执行、显式 `session_id` 命令执行、四种执行模式与统一审批中心
- 对修改操作进行逐步审批，高危命令硬阻断
- 持久化任务状态，应用重启后可手动恢复

### 串口与桌面集成

- 串口终端支持 300 到 4,000,000 波特率
- 支持数据位、校验位、停止位与手动 DTR/RTS 信号；在公开驱动 API 无法表达握手模式前，硬件/软件流控会被明确拒绝并给出错误
- 支持 DTR、RTS、Break、本地回显和设备独占锁
- 单实例启动（重复启动会聚焦已有窗口）、系统托盘、关闭按钮行为配置和按日写入的本地日志
- 可选每小时后台检查更新，自动下载完成后提示重启；关于页支持手动检查、下载和重启

### 外观与快捷键

- 离线终端主题，包括 GitHub、Dracula、Nord、TokyoNight、Catppuccin 等配色
- `.itermcolors` 导入
- 深色、浅色和固定主题分配
- 可自定义快捷键，并提供冲突检测

### 安全与运维控制

- 使用主密钥加密本地敏感数据
- 主机密钥校验与变更检测，指纹变化支持阻止、提醒或默认信任
- SSH 建立连接、指纹确认、连接成功在同一弹框内完成，成功后自动聚焦终端；后台重连的指纹确认会挂起在对应标签（以铃铛提示），不打断当前标签
- 会话可选 SSH 连接隧道（跳板机），支持连接测试和阶段进度，用于访问内网主机
- 总览中管理已信任主机指纹
- 集成 Linux、Windows、macOS 系统钥匙串
- 可选审计日志，记录连接、同步、密钥访问和批量操作

---

## 典型工作流

```text
1. 新建或导入会话。
2. 打开会话并进入终端标签页。
3. 按需分屏连接其它主机或窗格。
4. 使用 SFTP 传输文件，或运行宏完成重复任务。
5. 按需开启自动重连，或在任务中断后手动恢复。
```

---

## 平台支持

| 平台 | 交付格式 |
| --- | --- |
| Linux | binary、deb、rpm、AppImage、Flatpak |
| Windows | exe + NSIS 安装器 |
| macOS | universal `.app` zip |

发布产物包含 SHA-256 校验和、CycloneDX SBOM、来源证明和 Sigstore 签名。

---

## 快速开始

### 安装

从 [Releases](https://github.com/xuthus5/mssh/releases) 下载适合平台的产物，或使用对应的软件包格式安装。

```bash
# Linux Flatpak
flatpak install flathub io.github.xuthus5.mssh

# Linux AppImage
chmod +x mssh-*.AppImage
./mssh-*.AppImage

# macOS
unzip mssh-macos-*.zip
open mssh.app

# Windows
mssh-setup-*.exe
```

### 从源码运行

```bash
# 安装前端依赖
cd frontend && npm ci && cd ..

# 以开发模式启动桌面应用
wails3 task dev
```

### 第一次连接

1. 创建或导入会话。
2. 从侧边栏或会话资产中心打开会话。
3. 在同一工作区中使用终端、文件面板、隧道面板或宏操作。

---

## 开发

### 前置要求

- Go 1.27+（补丁版本以 `.go-version` 为准）
- Node.js 24+（精确版本以 `.node-version` 为准）
- [Wails v3 CLI](https://github.com/wailsapp/wails)，版本以 `.wails-version` 为准：`go install github.com/wailsapp/wails/v3/cmd/wails3@$(tr -d '\r\n' < .wails-version)`
- Linux 仅开发环境需要 GTK4 与 WebKitGTK 6.0 开发包

### 质量门禁

```bash
wails3 task ci
```

门禁会先校验本机 Go、Node.js、Wails 版本与上述三个文件**完全一致**，版本更高同样不通过（这是刻意的版本源约束）。
随后依次执行：

1. `golangci-lint run --timeout 5m ./...`（最新发布版，需用钉定的 Go 版本编译）
2. `go test -race -coverprofile=coverage.out -covermode=atomic -coverpkg=./internal/...,./pkg/... ./internal/... ./pkg/...`
3. `npm run check:source-limits`、`npm run check:bundle-budget`、`npm test`
4. `wails3 task build`

后端测试阶段面向 Linux：CI 在 `ubuntu-latest` 上执行，且部分用例断言 POSIX 路径与文件权限位。Windows 上请改用 `wails3 task test:windows`（配合 `wails3 task lint` 与 `go vet ./...`），不要期望完整 `ci` 门禁在 Windows 通过。

### 常用任务

```bash
wails3 task lint
wails3 task fmt
wails3 task test
wails3 task test:frontend
wails3 task test:e2e
wails3 task benchmark
wails3 task package
```

### 故障诊断

以 `MSSH_LOG_LEVEL=debug` 启动应用，将详细日志写入 `~/.mssh/logs/`，包含终端输入/输出链路的耗时与字节预览；前端终端 trace 也会自动转发到同一日志文件。

终端输出聚合（减少高频事件）可通过环境变量调整：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `MSSH_TERMINAL_BATCH_DISABLE` | 未设置 | 设为 `1` 关闭聚合 |
| `MSSH_TERMINAL_BATCH_IDLE_MS` | `10` | 聚合空闲刷新窗口（毫秒） |
| `MSSH_TERMINAL_BATCH_SIZE` | `16384` | 达到该字节数即刷新 |
| `MSSH_TERMINAL_BATCH_MAX` | `65536` | 最大缓冲字节数 |
| `MSSH_WEBVIEW_GPU` | 未设置 | 覆盖 WebView 硬件加速策略（`always`/`never`）；默认取「设置 → 终端 → 渲染 → 硬件加速」，重启生效，默认关闭以稳定对话框渲染 |

---

## 打包与发布

匹配 `v*` 的 Git 标签会触发发布流水线，产出各平台安装包和归档文件。

| 平台 | 产物 |
| --- | --- |
| Linux | binary、deb、rpm、AppImage、Flatpak |
| Windows | exe + NSIS 安装器 |
| macOS | universal `.app` zip |

打包细节见 [docs/packaging.md](docs/packaging.md)。

---

## 文档索引

- [docs/packaging.md](docs/packaging.md)
- [docs/performance-budgets.md](docs/performance-budgets.md)
- [docs/frontend-performance-notes.md](docs/frontend-performance-notes.md)
- [docs/design/](docs/design)
- [docs/ears-backend-review.md](docs/ears-backend-review.md)
- [docs/ears-frontend-review.md](docs/ears-frontend-review.md)

---

## 技术栈

| 层次 | 技术 |
| --- | --- |
| 前端 | React 19、TypeScript 7、Vite 8、Tailwind CSS 4、xterm.js 6 |
| 后端 | Go 1.27、Wails v3（GTK4 + WebKitGTK 6.0） |
| 数据库 | SQLite（modernc.org/sqlite） |
| SSH | golang.org/x/crypto、pkg/sftp |
| 加密 | Argon2id、AES-256-GCM |
| 钥匙串 | go-keyring |
| 串口 | go.bug.st/serial |
| 云 SDK | AWS SDK v2 |

---

## 参与贡献

提交或推送前必须运行本地门禁：

```bash
wails3 task ci
```

编码、测试和交付规则见仓库根目录的 `AGENTS.md`。

---

## 许可证

[MIT](LICENSE)
