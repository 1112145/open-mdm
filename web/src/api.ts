import { computed, ref } from 'vue'
import { labelOf, t } from './i18n'
import { say } from './server'

// Labels in other languages, such as { vi: 'Khách hàng' }.
type Labels = Record<string, string>

export interface Attribute {
  name: string
  label: string
  labels?: Labels
  normalizer: string
  required?: boolean
  survivorship: string
  format?: string
  pattern?: string
  max_length?: number
  allowed?: string[]
  code_list?: string
  ignore_words?: string[]
}
export interface Rule {
  attribute: string
  comparator: string
  weight: number
}
export interface Matching {
  method?: string
  blocking: string[] | null
  typo_blocking?: { name: string; with: string[] }
  rules: Rule[] | null
  auto_threshold: number
  auto_min_weight: number
  review_threshold: number
  review_min_weight: number
  statistical?: { auto: number; review: number; prior: number; attributes: unknown }
}
export interface ModelDefinition {
  name: string
  label: string
  labels?: Labels
  country_code?: string
  attributes: Attribute[]
  source_priority: string[] | null
  matching: Matching
  links?: { name: string; label: string; labels?: Labels; to: string }[]
}
export interface Model extends ModelDefinition {
  version: number
}
export interface SourceRecord {
  id: number
  source: string
  source_id: string
  attributes: Record<string, string>
  issues: Record<string, string>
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
export interface Link {
  type: string
  incoming: boolean
  entity_type: string
  source: string
  source_id: string
  golden_id: string
  name: string
}
export interface GoldenDetail extends Golden {
  records: SourceRecord[]
  corrections: { attribute: string; actor: string; created_at: string }[]
  links: Link[]
  history: { version: number; attributes: Record<string, string>; reason: string; actor: string; changed_at: string }[]
}
export interface Pair {
  id: number
  score: number
  a: SourceRecord
  b: SourceRecord
  parts: { attribute: string; similarity: number; effect: number }[] | null
}
export interface Job {
  id: number
  entity_type: string
  kind: string
  status: string
  name: string
  actor: string
  total: number
  done: number
  bad: number
  error: string
  created_at: string
  finished_at: string | null
}
export interface Quality {
  labelled: number
  same: number
  auto_precision: number
  auto_recall: number
  found: number
  review_share: number
}
export interface Compare {
  current: Quality
  proposed?: Quality
  model?: ModelDefinition
  based_on: number
  note?: string
}
export interface Effect {
  sampled: number
  pairs: number
  moves: Record<string, number>
  new_issues: number
  fixed_issues: number
}
export interface CodeList {
  name: string
  label: string
  codes: { code: string; label: string }[]
  mappings: { source: string; source_code: string; code: string }[]
  unmapped: { source: string; source_code: string; records: number }[]
}
export interface User {
  id: number
  email: string
  name: string
  role: string
  last_login: string
}
export interface Key {
  id: number
  name: string
  source: string
  created_by: string
  created_at: string
  last_used_at: string | null
  revoked_at: string | null
}
export interface Webhook {
  id: number
  url: string
  active: boolean
  failures: number
  last_error: string
}
export interface AuditEntry {
  id: number
  at: string
  actor: string
  action: string
  entity_type: string
  golden_id: string
  details: Record<string, unknown> | null
}
export interface Items<T> {
  items: T[]
}

const roles = ['', 'viewer', 'steward', 'admin']
export const me = ref<{ name: string; role: string }>()
export const signedOut = ref(false)
export const models = ref<Model[]>([])
const level = computed(() => roles.indexOf(me.value?.role ?? ''))
export const isSteward = computed(() => level.value >= 2)
export const isAdmin = computed(() => level.value >= 3)

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const form = body instanceof FormData
  const res = await fetch(`/api/v1${path}`, {
    method,
    headers: body === undefined || form ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined || form ? body : JSON.stringify(body),
  })
  if (res.status === 401) signedOut.value = true
  if (!res.ok) {
    const detail = await res.json().catch(() => null)
    throw new Error(detail?.error ?? t('Request failed ({status})', { status: res.status }))
  }
  return res.status === 204 ? (undefined as T) : res.json()
}

export async function loadModels() {
  models.value = (await api<{ models: Model[] }>('GET', '/models')).models
}
export const modelOf = (domain: string) => models.value.find((m) => m.name === domain)
export function domainLabel(domain: string) {
  const m = modelOf(domain)
  return m ? labelOf(m) : domain
}

// useTask runs one action at a time and keeps its error for the page to show.
export function useTask() {
  const busy = ref(false)
  const error = ref('')
  async function run(action: () => Promise<unknown>): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      await action()
      return true
    } catch (e) {
      error.value = message(e)
      return false
    } finally {
      busy.value = false
    }
  }
  return { busy, error, run }
}

export function message(e: unknown) {
  const text = say(e instanceof Error ? e.message : String(e))
  return text.charAt(0).toUpperCase() + text.slice(1)
}
export const words = (s: string) =>
  s
    .split(',')
    .map((w) => w.trim())
    .filter(Boolean)
