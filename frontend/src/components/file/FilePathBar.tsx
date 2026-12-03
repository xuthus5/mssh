import { useEffect, useState, type FormEvent, type KeyboardEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { normalizeRemotePath } from '@/lib/fileMutationCoordinator'
import { t } from '@/i18n'


interface Props {
  currentPath: string
  onNavigateTo: (path: string) => void
}

export function FilePathBar({ currentPath, onNavigateTo }: Props) {
  const editor = usePathEditor(currentPath, onNavigateTo)
  return <div className="border-b border-border">
    <div className="flex items-center gap-1 px-3 py-1.5">
      <PathEditor editor={editor} />
    </div>
    {editor.inputError ? <p role="alert" className="px-3 pb-1.5 text-xs text-destructive">{editor.inputError}</p> : null}
  </div>
}

function usePathEditor(currentPath: string, onNavigateTo: (path: string) => void) {
  const [value, setValue] = useState(currentPath)
  const [inputError, setInputError] = useState('')

  useEffect(() => {
    setValue(currentPath)
    setInputError('')
  }, [currentPath])

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const trimmed = value.trim()
    if (!trimmed) {
      setInputError(t('请输入目录路径'))
      return
    }
    if (!trimmed.startsWith('/')) {
      setInputError(t('目录路径必须以 / 开头'))
      return
    }
    const normalized = normalizeRemotePath(trimmed)
    setValue(normalized)
    setInputError('')
    onNavigateTo(normalized)
  }

  const keyDown = (event: KeyboardEvent) => {
    if (event.key !== 'Escape') return
    event.preventDefault()
    setValue(currentPath)
    setInputError('')
  }

  return { value, inputError, setValue, clearError: () => setInputError(''), submit, keyDown }
}

function PathEditor({ editor }: { editor: ReturnType<typeof usePathEditor> }) {
  return <form className="flex min-w-0 flex-1 items-center gap-1" onSubmit={editor.submit} onKeyDown={editor.keyDown}>
    <Input aria-label={t('目录路径')} aria-invalid={Boolean(editor.inputError)} maxLength={4096} className="h-7 min-w-0 flex-1 text-sm" value={editor.value} placeholder="/var/log" onChange={(event) => { editor.setValue(event.target.value); editor.clearError() }} />
    <Button size="xs" type="submit">{t('前往')}</Button>
  </form>
}
