import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { FileListView } from '@/components/file/FileListView'

const files = [
  { name: 'alpha.txt', path: '/alpha.txt', size: 30, modified: '2024-03-01 10:00:00', isDir: false },
  { name: 'bravo.txt', path: '/bravo.txt', size: 10, modified: '2024-01-01 10:00:00', isDir: false },
  { name: 'charlie.txt', path: '/charlie.txt', size: 20, modified: '2024-02-01 10:00:00', isDir: false },
]

function renderList(overrides: Partial<Parameters<typeof FileListView>[0]> = {}) {
  return render(
    <FileListView
      files={files}
      currentPath="/" loading={false} selected={null}
      onNavigateUp={vi.fn()} onSelect={vi.fn()} onNavigate={vi.fn()} onDownload={vi.fn()}
      {...overrides}
    />,
  )
}

function renderedFileNames(): string[] {
  return screen.getAllByRole('row').slice(1).map((row) => row.querySelector('td:nth-child(2) button')?.textContent ?? '')
}

describe('FileListView', () => {
  it('keeps horizontal scrolling on the outer list container', () => {
    const { container } = render(
      <FileListView
        files={[{ name: 'very-long-file-name-that-exceeds-the-panel-width.txt', path: '/very-long-file-name-that-exceeds-the-panel-width.txt', size: 1, modified: '', isDir: false }]}
        currentPath="/" loading={false} selected={null}
        onNavigateUp={vi.fn()} onSelect={vi.fn()} onNavigate={vi.fn()} onDownload={vi.fn()}
      />,
    )

    const scroller = container.firstElementChild
    const tableContainer = container.querySelector('[data-slot="table-container"]')
    expect(scroller).toHaveClass('overflow-auto')
    expect(tableContainer).toHaveClass('overflow-visible')
    expect(screen.getByText('very-long-file-name-that-exceeds-the-panel-width.txt')).toBeInTheDocument()
  })

  it('sorts by name and toggles its direction', async () => {
    const user = userEvent.setup()
    renderList()

    expect(renderedFileNames()).toEqual(['alpha.txt', 'bravo.txt', 'charlie.txt'])
    await user.click(screen.getByRole('button', { name: '按名称排序' }))
    expect(renderedFileNames()).toEqual(['charlie.txt', 'bravo.txt', 'alpha.txt'])
  })

  it('sorts by size and toggles its direction', async () => {
    const user = userEvent.setup()
    renderList()

    await user.click(screen.getByRole('button', { name: '按大小排序' }))
    expect(renderedFileNames()).toEqual(['bravo.txt', 'charlie.txt', 'alpha.txt'])
    await user.click(screen.getByRole('button', { name: '按大小排序' }))
    expect(renderedFileNames()).toEqual(['alpha.txt', 'charlie.txt', 'bravo.txt'])
  })

  it('sorts by modified time and toggles its direction', async () => {
    const user = userEvent.setup()
    renderList()

    await user.click(screen.getByRole('button', { name: '按修改时间排序' }))
    expect(renderedFileNames()).toEqual(['bravo.txt', 'charlie.txt', 'alpha.txt'])
    await user.click(screen.getByRole('button', { name: '按修改时间排序' }))
    expect(renderedFileNames()).toEqual(['alpha.txt', 'charlie.txt', 'bravo.txt'])
  })

  it('shows permissions and owner while keeping the parent entry first', () => {
    renderList({
      currentPath: '/srv',
      files: [{ name: 'alpha.txt', path: '/srv/alpha.txt', size: 30, modified: '2024-03-01 10:00:00', isDir: false, permissions: '-rw-r--r--', owner: '1000:1000' }],
    })

    expect(renderedFileNames()[0]).toBe('..')
    expect(screen.getByText('-rw-r--r--')).toBeInTheDocument()
    expect(screen.getByText('1000:1000')).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '权限' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '属主' })).toBeInTheDocument()
  })
})
