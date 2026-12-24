export interface MacroGroupItem {
  id: string
  name: string
  isDefault: boolean
  sortOrder: number
}

export const DEFAULT_MACRO_GROUP_NAME = '默认分组'

export interface MacroItem {
  id: string
  name: string
  shortcut: string
  command: string
  filePath: string
  groupId: string
  delayMs: number
  sortOrder: number
}

interface MacroValue {
  id: number
  name: string
  command: string
  file_path?: string
  shortcut?: string
  delay_ms?: number
  group_id?: number
  sort_order?: number
}

interface MacroGroupValue {
  id: number
  name: string
  is_default: boolean
  sort_order: number
}

export interface MacroGroupSection {
  group: MacroGroupItem
  macros: MacroItem[]
}

export function mapMacroGroups(values: readonly MacroGroupValue[] | null | undefined): MacroGroupItem[] {
  const groups = (values ?? []).map((group) => ({
    id: String(group.id),
    name: group.name,
    isDefault: group.is_default,
    sortOrder: group.sort_order,
  }))
  if (groups.some((group) => group.isDefault)) return groups
  return [{ id: 'default', name: DEFAULT_MACRO_GROUP_NAME, isDefault: true, sortOrder: 0 }, ...groups]
}

export function mapMacros(values: readonly MacroValue[] | null | undefined, groups: readonly MacroGroupItem[]): MacroItem[] {
  const defaultID = defaultMacroGroupID(groups)
  return (values ?? []).map((macro) => {
    const groupID = macro.group_id ? String(macro.group_id) : defaultID
    return {
      id: String(macro.id), name: macro.name, shortcut: macro.shortcut ?? '', command: macro.command,
      filePath: macro.file_path?.trim() ?? '',
      groupId: groups.some((group) => group.id === groupID) ? groupID : defaultID,
      delayMs: macro.delay_ms ?? 0, sortOrder: macro.sort_order ?? 0,
    }
  })
}

export function defaultMacroGroupID(groups: readonly MacroGroupItem[]): string {
  return groups.find((group) => group.isDefault)?.id ?? groups[0]?.id ?? 'default'
}

export function groupMacroSections(groups: readonly MacroGroupItem[], macros: readonly MacroItem[]): MacroGroupSection[] {
  return groups.map((group) => ({
    group,
    macros: macros.filter((macro) => macro.groupId === group.id),
  }))
}

export function macroCommandPreview(command: string): string {
  return command.split(/\r?\n/).find((line) => line.trim())?.trim() ?? ''
}

export function macroPreview(macro: MacroItem): string {
  return macro.filePath || macroCommandPreview(macro.command)
}

export function macroLineCount(command: string): number {
  return command.trim() ? command.split(/\r?\n/).length : 0
}
