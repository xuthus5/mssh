import { useState } from 'react'
import { Copy, Eye, EyeOff, Plug, PlugZap, RefreshCw, Save, ShieldAlert } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { LabeledSelect } from '@/components/ui/labeled-select'
import { Switch } from '@/components/ui/switch'
import { SettingsCard, SettingsHint, SettingsSectionHeader } from '@/components/settings/settings-ui'
import { buildMCPClientConfig, useMCPServerActions, useMCPServerController, type MCPServerDraft } from '@/components/settings/mcpServerRuntime'
import { t } from '@/i18n'
import { MCPExecutionMode, type MCPServerStatus } from '../../../bindings/github.com/xuthus5/mssh/internal/model/models'

const executionModeOptions = [
  { value: MCPExecutionMode.MCPExecutionReadOnly, label: '只读' },
  { value: MCPExecutionMode.MCPExecutionReadWrite, label: '可读写（高风险需审批）' },
  { value: MCPExecutionMode.MCPExecutionReadWriteAuto, label: '可读写（写入自动执行）' },
  { value: MCPExecutionMode.MCPExecutionYolo, label: 'YOLO（全部放行）' },
]

export function MCPServerCard() {
  const controller = useMCPServerController()
  const actions = useMCPServerActions(controller)
  const running = controller.status?.running === true
  return <div className="grid gap-5">
    <section>
      <SettingsSectionHeader title={t('MCP 服务器')} description={t('为外部 AI Agent 提供统一的会话发现、宏执行与 SSH 命令执行能力。服务仅监听本机回环地址。')} />
      <ServerOverview controller={controller} actions={actions} running={running} />
    </section>
    <ServerSettings controller={controller} actions={actions} />
    <ConnectionDetails controller={controller} actions={actions} running={running} />
  </div>
}

function ServerOverview({ controller, actions, running }: {
  controller: ReturnType<typeof useMCPServerController>
  actions: ReturnType<typeof useMCPServerActions>
  running: boolean
}) {
  const status = controller.status
  const endpoint = status?.url || t('MCP 服务器未启动')
  return <SettingsCard>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex min-w-0 items-center gap-3">
        {running ? <PlugZap className="size-5 shrink-0 text-emerald-600" /> : <Plug className="size-5 shrink-0 text-muted-foreground" />}
        <div className="min-w-0">
          <div className="flex items-center gap-2"><Badge variant={running ? 'secondary' : 'outline'}>{running ? t('运行中') : t('已停止')}</Badge><span className="truncate text-sm font-medium">{endpoint}</span></div>
          <p className="mt-1 text-xs text-muted-foreground">{running ? t('当前端口：${}', status?.port ?? 0) : t('默认端口 8765，可在停止状态修改。')}</p>
        </div>
      </div>
      <div className="flex gap-2">
        <Button size="sm" variant="outline" disabled={controller.pending !== null || controller.loading} onClick={actions.save}><Save data-icon="inline-start" />{t('保存配置')}</Button>
        <Button size="sm" variant={running ? 'destructive' : 'default'} disabled={controller.pending !== null || controller.loading} onClick={running ? actions.stop : actions.start}>{running ? t('停止') : t('启动')}</Button>
      </div>
    </div>
    {controller.error ? <p role="alert" className="mt-3 text-xs text-destructive">{controller.error}</p> : null}
    {status?.error ? <p role="alert" className="mt-3 text-xs text-destructive">{status.error}</p> : null}
  </SettingsCard>
}

function ServerSettings({ controller, actions }: {
  controller: ReturnType<typeof useMCPServerController>
  actions: ReturnType<typeof useMCPServerActions>
}) {
  const running = controller.status?.running === true
  const draft = controller.draft
  const update = controller.updateDraft
  return <section>
    <SettingsSectionHeader title={t('服务配置')} description={t('执行模式决定哪些命令自动放行，哪些需要审批；YOLO 模式会跳过全部审批。')} />
    <SettingsCard divided>
      <div className="grid gap-3 px-4 py-3 md:grid-cols-2">
        <Field label={t('监听端口')} hint={running ? t('服务运行中不能修改端口') : t('默认端口 8765')}>
          <Input aria-label={t('监听端口')} type="number" min={1} max={65535} value={draft.port} disabled={running || controller.pending !== null} onChange={(event) => update({ port: event.target.value })} />
        </Field>
        <Field label={t('执行模式')} hint={t('控制命令执行时的审批策略')}>
          <LabeledSelect ariaLabel={t('执行模式')} value={draft.executionMode} options={executionModeOptions.map((item) => ({ ...item, label: t(item.label) }))} onValueChange={(value) => update({ executionMode: value as MCPExecutionMode })} disabled={controller.pending !== null} />
        </Field>
        <Field label={t('命令超时（秒）')} hint={t('单次执行最长等待时间，范围 1-300 秒')}>
          <Input aria-label={t('命令超时（秒）')} type="number" min={1} max={300} value={draft.commandTimeoutSeconds} onChange={(event) => update({ commandTimeoutSeconds: event.target.value })} />
        </Field>
        <Field label={t('最大输出（字节）')} hint={t('超出部分会被截断，范围 1024-4194304 字节')}>
          <Input aria-label={t('最大输出（字节）')} type="number" min={1024} max={4194304} value={draft.maxOutputBytes} onChange={(event) => update({ maxOutputBytes: event.target.value })} />
        </Field>
      </div>
      <div className="flex items-center justify-between gap-4 px-4 py-3">
        <div><div className="text-sm font-medium">{t('随应用自动启动')}</div><p className="mt-1 text-xs text-muted-foreground">{t('应用启动后自动开启 MCP 服务。')}</p></div>
        <Switch aria-label={t('随应用自动启动')} checked={draft.autoStart} disabled={controller.pending !== null} onCheckedChange={(checked) => update({ autoStart: checked })} />
      </div>
      {draft.executionMode === MCPExecutionMode.MCPExecutionYolo ? <YoloWarning /> : null}
      <div className="flex justify-end px-4 py-3"><Button size="sm" variant="outline" disabled={controller.pending !== null} onClick={actions.save}><Save data-icon="inline-start" />{t('保存配置')}</Button></div>
    </SettingsCard>
  </section>
}

function Field({ label, hint, children }: { label: string; hint: string; children: React.ReactNode }) {
  return <div className="grid gap-1.5"><span className="text-xs font-medium text-muted-foreground">{label}</span>{children}<span className="text-[11px] text-muted-foreground">{hint}</span></div>
}

function YoloWarning() {
  return <div className="mx-4 my-3 flex gap-2 rounded-xl border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive"><ShieldAlert className="mt-0.5 size-4 shrink-0" /><div><div className="font-medium">{t('YOLO 模式已选择')}</div><p className="mt-0.5 leading-relaxed">{t('保存或启动前会再次确认。启用后所有 MCP 命令将不再经过审批，请仅连接可信的 AI Agent。')}</p></div></div>
}

function ConnectionDetails({ controller, actions, running }: {
  controller: ReturnType<typeof useMCPServerController>
  actions: ReturnType<typeof useMCPServerActions>
  running: boolean
}) {
  const [showToken, setShowToken] = useState(false)
  const token = controller.status?.token ?? ''
  const config = buildMCPClientConfig(controller.status, controller.draft, showToken)
  const actualConfig = buildMCPClientConfig(controller.status, controller.draft, true)
  return <section>
    <SettingsSectionHeader title={t('连接与鉴权')} description={t('外部客户端使用 HTTP MCP 地址和 Bearer Token 连接。Token 默认隐藏，不会写入普通配置文件。')} />
    <SettingsCard>
      <div className="grid gap-3">
        <div className="grid gap-1.5">
          <span className="text-xs font-medium text-muted-foreground">{t('服务地址')}</span>
          <code className="rounded-lg border border-border bg-muted/40 px-3 py-2 font-mono text-xs">{controller.status?.url || `http://127.0.0.1:${controller.draft.port || 8765}/mcp`}</code>
        </div>
        <TokenRow token={token} showToken={showToken} onToggle={() => setShowToken((current) => !current)} copy={() => actions.copy('copy-token', () => token, t('已复制 MCP Token'))} regenerate={actions.regenerate} disabled={controller.pending !== null} running={running} />
        <ClientConfig value={config} copy={() => actions.copy('copy-config', () => actualConfig, t('已复制客户端配置'))} disabled={controller.pending !== null} />
      </div>
    </SettingsCard>
    <SettingsHint>{t('MCP 服务不绑定单个会话；每次工具调用通过 session_id 指定目标会话。')}</SettingsHint>
  </section>
}

function TokenRow({ token, showToken, onToggle, copy, regenerate, disabled, running }: {
  token: string; showToken: boolean; onToggle: () => void; copy: () => void; regenerate: () => void; disabled: boolean; running: boolean
}) {
  return <div className="grid gap-1.5">
    <span className="text-xs font-medium text-muted-foreground">{t('访问 Token')}</span>
    <div className="flex flex-wrap gap-2">
      <Input aria-label={t('访问 Token')} type={showToken ? 'text' : 'password'} value={token} readOnly className="min-w-48 flex-1 font-mono" placeholder={running ? '' : t('启动服务后生成')} />
      <Button size="sm" variant="outline" disabled={!token} onClick={onToggle}>{showToken ? <EyeOff data-icon="inline-start" /> : <Eye data-icon="inline-start" />}{showToken ? t('隐藏 Token') : t('显示 Token')}</Button>
      <Button size="sm" variant="outline" disabled={disabled || !token} onClick={copy}><Copy data-icon="inline-start" />{t('复制 Token')}</Button>
      <Button size="sm" variant="outline" disabled={disabled} onClick={regenerate}><RefreshCw data-icon="inline-start" />{t('轮换 Token')}</Button>
    </div>
  </div>
}

function ClientConfig({ value, copy, disabled }: { value: string; copy: () => void; disabled: boolean }) {
  return <div className="grid gap-1.5">
    <div className="flex items-center justify-between gap-2"><span className="text-xs font-medium text-muted-foreground">{t('客户端配置示例')}</span><Button size="sm" variant="outline" disabled={disabled} onClick={copy}><Copy data-icon="inline-start" />{t('复制配置')}</Button></div>
    <pre className="max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-xl border border-border bg-muted/40 p-3 font-mono text-xs text-foreground">{value}</pre>
  </div>
}
