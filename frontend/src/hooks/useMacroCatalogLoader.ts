import { useCallback, useEffect, useRef, useState } from 'react'
import { logger } from '@/lib/logger'
import { mapMacroGroups, mapMacros, type MacroGroupItem, type MacroItem } from '@/lib/macroCatalog'
import { isMacroMutationActive, onMacroCatalogChanged } from '@/lib/macroMutationCoordinator'
import { MacroService } from '@/lib/wails'

interface CatalogState {
  macros: MacroItem[]
  groups: MacroGroupItem[]
  loading: boolean
  error: string
}

interface ReloadOptions {
  allowDuringAction?: boolean
  allowDuringMutation?: boolean
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

async function loadCatalog() {
  const groupsPromise = typeof MacroService.ListGroups === 'function'
    ? MacroService.ListGroups()
    : Promise.resolve([])
  const [groupRows, macroRows] = await Promise.all([groupsPromise, MacroService.List()])
  const groups = mapMacroGroups(groupRows)
  return { groups, macros: mapMacros(macroRows, groups) }
}

export function useMacroCatalogLoader(sourceLabel: string, source: symbol, actionActive: { current: boolean }) {
  const [state, setState] = useState<CatalogState>({ macros: [], groups: [], loading: true, error: '' })
  const lifecycle = useRef(0)
  const loadRequest = useRef(0)
  const loadTask = useRef<Promise<void> | null>(null)

  useEffect(() => {
    const token = ++lifecycle.current
    return () => { if (lifecycle.current === token) lifecycle.current++ }
  }, [])

  const reload = useCallback((options: ReloadOptions = {}): Promise<void> => {
    if (!options.allowDuringAction && actionActive.current) return Promise.resolve()
    if (!options.allowDuringMutation && isMacroMutationActive()) return Promise.resolve()
    if (loadTask.current && !options.allowDuringMutation) return loadTask.current
    const token = lifecycle.current
    const request = ++loadRequest.current
    const isCurrent = () => lifecycle.current === token && loadRequest.current === request
    setState((current) => ({ ...current, loading: true, error: '' }))
    const task = loadCatalog()
      .then((catalog) => { if (isCurrent()) setState({ ...catalog, loading: false, error: '' }) })
      .catch((error: unknown) => {
        if (!isCurrent()) return
        const message = errorMessage(error)
        setState((current) => ({ ...current, loading: false, error: message }))
        logger.error(`${sourceLabel} load failed`, error)
      })
      .finally(() => { if (loadTask.current === task) loadTask.current = null })
    loadTask.current = task
    return task
  }, [actionActive, sourceLabel])

  useEffect(() => { void reload() }, [reload])
  useEffect(() => onMacroCatalogChanged(source, () => {
    void reload({ allowDuringAction: true, allowDuringMutation: true })
  }), [reload, source])

  const waitForLoad = useCallback(() => loadTask.current ?? Promise.resolve(), [])
  return { ...state, reload, waitForLoad }
}
