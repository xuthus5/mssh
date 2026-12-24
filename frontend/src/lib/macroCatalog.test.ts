import { describe, expect, it } from 'vitest'
import { mapMacros, mapMacroGroups, macroPreview } from '@/lib/macroCatalog'

describe('macroCatalog file metadata', () => {
  it('maps file paths and prefers them in previews', () => {
    const groups = mapMacroGroups([{ id: 1, name: '默认分组', is_default: true, sort_order: 0 }])
    const macros = mapMacros([{
      id: 12, name: 'deploy', command: 'echo fallback', file_path: ' /opt/mssh/deploy.sh ',
      group_id: 1, delay_ms: 0, sort_order: 0,
    }], groups)

    expect(macros[0]?.filePath).toBe('/opt/mssh/deploy.sh')
    expect(macroPreview(macros[0]!)).toBe('/opt/mssh/deploy.sh')
  })

  it('tolerates legacy macros without file paths', () => {
    const groups = mapMacroGroups([{ id: 1, name: '默认分组', is_default: true, sort_order: 0 }])
    const macros = mapMacros([{ id: 13, name: 'uptime', command: 'uptime', group_id: 1 }], groups)

    expect(macros[0]?.filePath).toBe('')
    expect(macroPreview(macros[0]!)).toBe('uptime')
  })
})
