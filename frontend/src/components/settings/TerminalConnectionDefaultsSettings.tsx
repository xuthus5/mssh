import { Input } from '@/components/ui/input'
import { LabeledSelect } from '@/components/ui/labeled-select'
import { Switch } from '@/components/ui/switch'
import { SettingsCard, SettingsSectionHeader } from '@/components/settings/settings-ui'
import { MAX_KEEP_ALIVE_SECONDS, MIN_KEEP_ALIVE_SECONDS } from '@/hooks/keepAliveSettings'
import { t } from '@/i18n'

const TERMINAL_TYPE_OPTIONS = ['xterm-256color', 'xterm', 'vt100', 'linux'].map((value) => ({
  value,
  label: value,
}))

interface Props {
  maxPoolSize: string
  defaultKeepAlive: string
  shellProtection: boolean
  defaultTermType: string
  onMaxPoolSizeChange: (value: string) => void
  onDefaultKeepAliveChange: (value: string) => void
  onShellProtectionChange: (value: boolean) => void
  onDefaultTermTypeChange: (value: string) => void
}

function ConnectionNumberField({ id, label, value, min = 1, max, onChange }: {
  id: string
  label: string
  value: string
  min?: number
  max?: number
  onChange: (value: string) => void
}) {
  return <div className="flex flex-col gap-1.5">
    <label htmlFor={id} className="text-xs font-medium text-muted-foreground">{label}</label>
    <Input id={id} type="number" min={min} max={max} value={value} onChange={(event) => onChange(event.target.value)} aria-label={label} />
  </div>
}

export function TerminalConnectionDefaultsSettingsSection(props: Props) {
  return <div>
    <SettingsSectionHeader title={t('连接默认')} description={t('控制终端连接池容量、SSH 保活与默认 TERM 类型。')} />
    <SettingsCard>
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-2 gap-3">
          <ConnectionNumberField id="terminal-max-pool-size" label={t('最大终端池大小')} value={props.maxPoolSize} onChange={props.onMaxPoolSizeChange} />
          <ConnectionNumberField id="terminal-default-keepalive" label={t('默认保活间隔 (秒)')} value={props.defaultKeepAlive} min={MIN_KEEP_ALIVE_SECONDS} max={MAX_KEEP_ALIVE_SECONDS} onChange={props.onDefaultKeepAliveChange} />
        </div>
        <p className="text-xs text-muted-foreground">{t('SSH 保活有效范围为 5–86400 秒；0 或留空使用程序默认值。')}</p>
        <div className="flex items-center justify-between gap-4 border-t border-border pt-3">
          <div className="min-w-0">
            <label htmlFor="terminal-shell-protection" className="text-xs font-medium text-muted-foreground">{t('Shell 空闲保护')}</label>
            <p className="mt-1 text-xs text-muted-foreground">{t('连接 SSH 终端时自动执行 export TMOUT=0，尝试关闭服务端 Shell 的空闲登出；不会写入会话启动命令。')}</p>
          </div>
          <Switch id="terminal-shell-protection" aria-label={t('Shell 空闲保护')} checked={props.shellProtection} onCheckedChange={props.onShellProtectionChange} />
        </div>
        <div className="flex flex-col gap-1.5">
          <label className="text-xs font-medium text-muted-foreground">{t('默认终端类型')}</label>
          <LabeledSelect
            ariaLabel={t('默认终端类型')}
            value={props.defaultTermType}
            options={TERMINAL_TYPE_OPTIONS}
            onValueChange={props.onDefaultTermTypeChange}
          />
        </div>
      </div>
    </SettingsCard>
  </div>
}
