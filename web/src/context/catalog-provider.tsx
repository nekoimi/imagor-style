import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react'
import { api, ApiError } from '@/lib/api'

export type Parameters = {
  width: number
  height: number
  fit: string
  position: string
  quality: number
  format: string
  source_color?: string
  output?: string
  h_align?: string
  v_align?: string
  h_flip?: boolean
  v_flip?: boolean
  trim?: boolean
  trim_by?: string
  trim_tolerance?: number
  crop?: { left: number; top: number; right: number; bottom: number }
  padding?: { left: number; top: number; right: number; bottom: number }
  width_expression?: string
  height_expression?: string
  filters?: { name: string; args: string[]; image_parameters?: Parameters }[]
}
export type Version = {
  revision: string
  parameters: Parameters
  source: string
  source_url: string
  published_at: string
}
export type Style = {
  label: string
  group: string
  source: string
  enabled: boolean
  draft: Parameters
  versions: Version[]
}
type Source = { label: string; source_url: string; enabled: boolean }
type Catalog = {
  revision: number
  default_source: string
  fetch_allowed_sources: string[] | null
  sources: Record<string, Source>
  styles: Record<string, Style>
}

type Status = {
  enabled: boolean
  connected: boolean
  imagor_url: string
  public_url: string
}
type Value = {
  catalog: Catalog | null
  status: Status | null
  loading: boolean
  error: string
  refresh: () => Promise<void>
  mutate: (path: string, method: string, body?: object) => Promise<Catalog>
}
const CatalogContext = createContext<Value | null>(null)
export function CatalogProvider({ children }: { children: ReactNode }) {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [status, setStatus] = useState<Status | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  async function refresh() {
    try {
      setCatalog(await api<Catalog>('/management/catalog'))
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载失败')
    } finally {
      setLoading(false)
    }
    void api<Status>('/management/status')
      .then(setStatus)
      .catch(() => setStatus(null))
  }
  useEffect(() => {
    let active = true
    void api<Catalog>('/management/catalog')
      .then((result) => {
        if (active) setCatalog(result)
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : '加载失败')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    void api<Status>('/management/status')
      .then((result) => {
        if (active) setStatus(result)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [])
  async function mutate(path: string, method: string, body: object = {}) {
    if (!catalog) throw new Error('配置尚未加载')
    try {
      const next = await api<Catalog>(`/management${path}`, method, {
        ...body,
        revision: catalog.revision,
      })
      setCatalog(next)
      return next
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) await refresh()
      throw err
    }
  }
  return (
    <CatalogContext
      value={{ catalog, status, loading, error, refresh, mutate }}
    >
      {children}
    </CatalogContext>
  )
}
// eslint-disable-next-line react-refresh/only-export-components
export function useCatalog() {
  const context = useContext(CatalogContext)
  if (!context) throw new Error('CatalogProvider is required')
  return context
}
