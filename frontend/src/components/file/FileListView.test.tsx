import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { FileListView } from '@/components/file/FileListView'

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
})
