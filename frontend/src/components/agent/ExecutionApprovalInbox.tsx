import { Clock3, ShieldAlert } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { t } from '@/i18n'
import type { ExecutionApprovalRequest } from '../../../bindings/github.com/xuthus5/mssh/internal/model/models'

function riskLabel(risk: ExecutionApprovalRequest['risk_level']): string {
  switch (risk) {
    case 'l0_read_only': return t('L0 只读')
    case 'l1_write': return t('L1 写入')
    case 'l2_high': return t('L2 高风险')
    case 'l3_critical': return t('L3 极高风险')
    default: return String(risk)
  }
}

function sourceLabel(source: string): string {
  return source === 'mcp' ? 'MCP' : t('AI Agent')
}

export function ExecutionApprovalInbox({ approvals, pending, error, onResolve }: {
  approvals: ExecutionApprovalRequest[]
  pending: string | null
  error?: string
  onResolve: (id: string, approved: boolean) => Promise<void>
}) {
  if (approvals.length === 0 && !error) return null
  return <section className="grid gap-2 border-b border-amber-500/40 bg-amber-500/10 p-3" aria-label={t('外部执行审批')}>
    {approvals.length > 0 ? <div className="flex items-center gap-2 text-xs font-medium text-foreground"><ShieldAlert className="size-4 shrink-0 text-amber-500" /><span>{t('有 ${} 个外部执行请求等待审批', approvals.length)}</span></div> : null}
    {approvals.map((approval) => <ApprovalCard key={approval.id} approval={approval} pending={pending === approval.id} onResolve={onResolve} />)}
    {approvals.some((item) => item.risk_level === 'l3_critical') ? <p className="flex items-start gap-1.5 text-xs text-destructive"><ShieldAlert className="mt-0.5 size-3.5 shrink-0" />{t('L3 为最高风险，请确认命令来源与影响后再批准。')}</p> : null}
    {error ? <p role="alert" className="text-xs text-destructive">{error}</p> : null}
  </section>
}

function ApprovalCard({ approval, pending, onResolve }: {
  approval: ExecutionApprovalRequest
  pending: boolean
  onResolve: (id: string, approved: boolean) => Promise<void>
}) {
  const critical = approval.risk_level === 'l3_critical'
  return <div className={critical ? 'grid gap-2 rounded-xl border border-destructive/50 bg-background p-3 shadow-sm' : 'grid gap-2 rounded-xl border border-amber-500/60 bg-background p-3 shadow-sm'}>
    <div className="flex flex-wrap items-center gap-2">
      <Badge variant={critical ? 'destructive' : 'outline'}>{riskLabel(approval.risk_level)}</Badge>
      <Badge variant="secondary">{sourceLabel(approval.source)}</Badge>
      <span className="text-xs font-medium text-foreground">{approval.session_name || `#${approval.session_id}`}</span>
      <code className="text-xs text-muted-foreground">{approval.tool}</code>
      <span className="ml-auto flex items-center gap-1 text-[11px] text-muted-foreground"><Clock3 className="size-3" />{t('超时自动拒绝')}</span>
    </div>
    <p className="text-sm font-medium text-foreground">{approval.summary || t('请求执行命令')}</p>
    {approval.command_preview ? <pre className="max-h-36 overflow-auto whitespace-pre-wrap break-all rounded-lg border border-border bg-muted/40 p-2 font-mono text-xs text-foreground">{approval.command_preview}</pre> : null}
    <div className="flex justify-end gap-2"><Button size="sm" variant="outline" disabled={pending} onClick={() => { void onResolve(approval.id, false) }}>{t('拒绝')}</Button><Button size="sm" variant={critical ? 'destructive' : 'default'} disabled={pending} onClick={() => { void onResolve(approval.id, true) }}>{critical ? t('确认高危并批准') : t('批准')}</Button></div>
  </div>
}
