import { MacroCatalogPanel } from '@/components/macro/MacroCatalogPanel'
import { t } from '@/i18n'

export function MacrosWorkspace() {
  return <div className="flex min-h-0 flex-1 flex-col bg-background p-4" aria-label={t('宏工作区')}>
    <div className="min-h-0 flex-1 overflow-hidden rounded-xl border border-border bg-card shadow-sm">
      <MacroCatalogPanel title={t('宏目录')} sourceLabel="workspace-macros" showRefresh />
    </div>
  </div>
}
