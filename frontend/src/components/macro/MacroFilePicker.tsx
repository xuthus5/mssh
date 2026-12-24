import { useState } from 'react'
import { Dialogs } from '@wailsio/runtime'
import { FileText } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { t } from '@/i18n'
import { isNativeDialogCancellation } from '@/lib/nativeDialog'

interface Props {
  value: string
  busy: boolean
  onChange: (value: string) => void
}

export function MacroFilePicker({ value, busy, onChange }: Props) {
  const [error, setError] = useState('')
  const choose = async () => {
    if (busy) return
    setError('')
    try {
      const selected = await Dialogs.OpenFile({
        Title: t('选择宏脚本文件'), CanChooseFiles: true, CanChooseDirectories: false,
        AllowsMultipleSelection: false,
      })
      const path = typeof selected === 'string' ? selected : Array.isArray(selected) ? selected[0] ?? '' : ''
      if (path) onChange(path)
    } catch (caught: unknown) {
      if (isNativeDialogCancellation(caught)) return
      setError(t('选择宏文件失败: ${}', caught instanceof Error ? caught.message : String(caught)))
    }
  }
  return <div className="flex flex-col gap-1.5 text-xs font-medium text-muted-foreground">
    <span>{t('本地脚本文件')}</span>
    <div className="flex items-center gap-1.5">
      <Input aria-label={t('本地脚本文件')} disabled={busy} value={value} maxLength={4096}
        placeholder={t('选择本地脚本，执行时读取内容并发送')}
        onChange={(event) => onChange(event.target.value)} />
      <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => { void choose() }}>
        <FileText data-icon="inline-start" />{t('选择文件')}
      </Button>
      {value ? <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => onChange('')}>{t('清除')}</Button> : null}
    </div>
    <span className="text-xs font-normal text-muted-foreground">{t('填写文件路径时优先读取该文件；留空则执行上方命令。')}</span>
    {error ? <p role="alert" className="text-xs text-destructive">{error}</p> : null}
  </div>
}
