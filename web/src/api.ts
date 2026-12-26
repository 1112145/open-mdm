import { ref } from 'vue'

export interface Attribute {
  name: string
  label: string
}
export interface Model {
  name: string
  label: string
  attributes: Attribute[]
}
export interface SourceRecord {
  id: number
  source: string
  source_id: string
  attributes: Record<string, string>
  updated_at: string
}
export interface Golden {
  id: string
  entity_type: string
  attributes: Record<string, string>
  provenance: Record<string, number>
  version: number
  updated_at: string
  source_count: number
}
export interface GoldenDetail extends Golden {
  records: SourceRecord[]
  history: { version: number; attributes: Record<string, string>; reason: string; changed_at: string }[]
}
export interface Review {
  id: number
  score: number
  a: SourceRecord
  b: SourceRecord
}

const tokenKey = 'open-mdm-token'
export const needsToken = ref(false)
export const models = ref<Model[]>([])

export function setToken(token: string) {
  sessionStorage.setItem(tokenKey, token)
  needsToken.value = false
}

async function request<T>(path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  const token = sessionStorage.getItem(tokenKey)
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch(`/api/v1${path}`, {
    method: body === undefined ? 'GET' : 'POST',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 401) needsToken.value = true
  if (!res.ok) {
    const detail = await res.json().catch(() => null)
    throw new Error(detail?.error ?? `Request failed (${res.status})`)
  }
  return res.status === 204 ? (undefined as T) : res.json()
}

export async function loadModels() {
  models.value = (await request<{ models: Model[] }>('/models')).models
}
export const listGolden = (domain: string, q: string, after: string) =>
  request<{ items: Golden[]; next: string }>(`/domains/${domain}/golden?${new URLSearchParams({ q, after })}`)
export const getGolden = (id: string) => request<GoldenDetail>(`/golden/${id}`)
export const listReviews = (domain: string) => request<{ items: Review[] }>(`/domains/${domain}/reviews`)
export const decide = (id: number, decision: 'merge' | 'reject') => request<void>(`/reviews/${id}`, { decision })
export const split = (id: number) => request<{ golden_id: string }>(`/source-records/${id}/split`, {})

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e))
export const time = (s: string) => new Date(s).toLocaleString()
