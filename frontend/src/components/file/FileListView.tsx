import { useMemo, useState, type UIEvent } from 'react'
import { ArrowDown, ArrowUp, ArrowUpDown, File, FolderOpen, FolderUp } from 'lucide-react'
import type { FileInfo } from '@/hooks/useFileTransfer'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { normalizeRemotePath } from '@/lib/fileMutationCoordinator'
import { computeVirtualWindow } from '@/lib/virtualWindow'
import { t } from '@/i18n'
import { nextFileSortState, sortFileInfos, type FileSortKey, type FileSortState } from '@/components/file/fileListViewSort'


interface Props {
  files: FileInfo[]
  currentPath: string
  loading: boolean
  selected: FileInfo | null
  onNavigateUp: () => void
  onSelect: (file: FileInfo) => void
  onNavigate: (path: string) => void
  onDownload: (path: string) => void
  isMutationBusy?: (file: FileInfo) => boolean
}

const ROW_HEIGHT = 36
const COLUMN_COUNT = 6

export function FileListView(props: Props) {
  const [scrollTop, setScrollTop] = useState(0)
  const [viewportHeight, setViewportHeight] = useState(360)
  const [sort, setSort] = useState<FileSortState>({ key: 'name', direction: 'asc' })
  const files = useMemo(() => sortFileInfos(props.files, sort), [props.files, sort])
  if (props.loading) return <EmptyRow text={t('加载中...')} />
  const showParent = normalizeRemotePath(props.currentPath) !== '/'
  if (files.length === 0 && !showParent) return <EmptyRow text={t('空目录')} />
  const windowed = computeVirtualWindow({
    count: files.length,
    estimateSize: ROW_HEIGHT,
    scrollOffset: scrollTop,
    viewportSize: viewportHeight || Math.min(files.length, 30) * ROW_HEIGHT,
    overscan: files.length <= 40 ? files.length : 6,
  })
  const handleSort = (key: FileSortKey) => setSort((current) => nextFileSortState(current, key))
  return (
    <div className="h-full overflow-auto" onScroll={(event: UIEvent<HTMLDivElement>) => {
      setScrollTop(event.currentTarget.scrollTop)
      setViewportHeight(event.currentTarget.clientHeight)
    }}>
      <Table containerClassName="overflow-visible">
        <TableHeader>
          <TableRow>
            <TableHead className="w-8" />
            <SortableTableHead label={t('名称')} ariaLabel={t('按名称排序')} column="name" sort={sort} onSort={handleSort} />
            <SortableTableHead label={t('大小')} ariaLabel={t('按大小排序')} column="size" sort={sort} onSort={handleSort} className="text-right" />
            <TableHead className="text-xs">{t('权限')}</TableHead>
            <TableHead className="text-xs">{t('属主')}</TableHead>
            <SortableTableHead label={t('修改时间')} ariaLabel={t('按修改时间排序')} column="modified" sort={sort} onSort={handleSort} className="text-right" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {showParent ? <ParentDirectoryRow onNavigateUp={props.onNavigateUp} /> : null}
          {files.length === 0 ? <TableRow><TableCell colSpan={COLUMN_COUNT} className="text-center text-muted-foreground">{t('空目录')}</TableCell></TableRow> : null}
          {windowed.startIndex > 0 ? (
            <TableRow aria-hidden="true"><TableCell colSpan={COLUMN_COUNT} style={{ height: windowed.startIndex * ROW_HEIGHT, padding: 0 }} /></TableRow>
          ) : null}
          {windowed.items.map((item) => <FileListRow key={files[item.index].path}
            file={files[item.index]} selected={props.selected?.path === files[item.index].path}
            busy={props.isMutationBusy?.(files[item.index]) ?? false}
            onSelect={props.onSelect} onNavigate={props.onNavigate} onDownload={props.onDownload} />)}
          {windowed.endIndex < files.length - 1 ? (
            <TableRow aria-hidden="true"><TableCell colSpan={COLUMN_COUNT} style={{ height: (files.length - windowed.endIndex - 1) * ROW_HEIGHT, padding: 0 }} /></TableRow>
          ) : null}
        </TableBody>
      </Table>
    </div>
  )
}

function SortableTableHead({ label, ariaLabel, column, sort, onSort, className }: {
  label: string
  ariaLabel: string
  column: FileSortKey
  sort: FileSortState
  onSort: (key: FileSortKey) => void
  className?: string
}) {
  const active = sort.key === column
  const Icon = active ? (sort.direction === 'asc' ? ArrowUp : ArrowDown) : ArrowUpDown
  return <TableHead className={className} aria-sort={active ? (sort.direction === 'asc' ? 'ascending' : 'descending') : 'none'}>
    <button type="button" aria-label={ariaLabel} className={`inline-flex cursor-pointer items-center gap-1 hover:text-primary ${className?.includes('text-right') ? 'ml-auto' : ''}`}
      onClick={() => onSort(column)}>
      <span>{label}</span>
      <Icon aria-hidden="true" className={active ? 'size-3.5 text-primary' : 'size-3.5 text-muted-foreground'} />
    </button>
  </TableHead>
}

function ParentDirectoryRow({ onNavigateUp }: { onNavigateUp: () => void }) {
  return <TableRow className="cursor-pointer hover:bg-muted/60" onClick={onNavigateUp}>
    <TableCell><FolderUp className="size-4" /></TableCell>
    <TableCell><button type="button" aria-label={t('上级目录')} className="cursor-pointer text-left hover:underline" onClick={(event) => { event.stopPropagation(); onNavigateUp() }}>..</button></TableCell>
    <TableCell className="text-right">-</TableCell>
    <TableCell className="text-xs text-muted-foreground">-</TableCell>
    <TableCell className="text-xs text-muted-foreground">-</TableCell>
    <TableCell className="text-right text-xs">-</TableCell>
  </TableRow>
}

function FileListRow({ file, selected, busy, onSelect, onNavigate, onDownload }: {
  file: FileInfo
  selected: boolean
  busy: boolean
  onSelect: Props['onSelect']
  onNavigate: Props['onNavigate']
  onDownload: Props['onDownload']
}) {
  return <TableRow data-state={selected ? 'selected' : undefined} aria-disabled={busy}
    onClick={() => onSelect(file)} onContextMenu={() => onSelect(file)}>
    <TableCell>{file.isDir ? <FolderOpen className="size-4" /> : <File className="size-4" />}</TableCell>
    <TableCell>
      <button type="button" disabled={busy} className="cursor-pointer text-left hover:underline disabled:cursor-not-allowed disabled:opacity-50"
        onClick={() => { if (file.isDir) onNavigate(file.path) }}
        onDoubleClick={() => { if (!file.isDir) onDownload(file.path) }}>{file.name}</button>
    </TableCell>
    <TableCell className="text-right">{file.isDir ? '-' : formatFileSize(file.size)}</TableCell>
    <TableCell className="font-mono text-xs text-muted-foreground">{file.permissions || '-'}</TableCell>
    <TableCell className="text-xs text-muted-foreground">{file.owner || '-'}</TableCell>
    <TableCell className="text-right text-xs">{file.modified || '-'}</TableCell>
  </TableRow>
}

function EmptyRow({ text }: { text: string }) {
  return <Table><TableBody><TableRow><TableCell colSpan={COLUMN_COUNT} className="text-center text-muted-foreground">{text}</TableCell></TableRow></TableBody></Table>
}

export function formatFileSize(bytes: number): string {
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.floor(Math.log(bytes) / Math.log(1024))
  if (index >= units.length) return `${bytes} B`
  return `${(bytes / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`
}
