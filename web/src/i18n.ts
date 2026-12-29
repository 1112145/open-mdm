import { ref, watchEffect } from 'vue'
import { vi } from './vi'

// English text is its own key. The type checker refuses a text without a
// Vietnamese translation, and a translation whose {placeholders} differ.
export type Text = keyof typeof vi
type Holes<S> = S extends `${string}{${infer K}}${infer Rest}` ? K | Holes<Rest> : never
type Values<S> = [Holes<S>] extends [never] ? [] : [values: Record<Holes<S>, string | number>]
// The texts without placeholders.
export type Plain = { [K in Text]: [Holes<K>] extends [never] ? K : never }[Text]
type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type Checked = { [K in Text]: Same<Holes<K>, Holes<(typeof vi)[K]>> extends true ? (typeof vi)[K] : `other placeholders than: ${K}` }
const vietnamese: Checked = vi

export type Language = 'en' | 'vi'
export const languages: Record<Language, string> = { en: 'English', vi: 'Tiếng Việt' }
export const isLanguage = (x: unknown): x is Language => x === 'en' || x === 'vi'

const stored = localStorage.getItem('language')
export const lang = ref<Language>(isLanguage(stored) ? stored : navigator.language.startsWith('vi') ? 'vi' : 'en')
watchEffect(() => (document.documentElement.lang = lang.value))

export function choose(l: Language) {
  lang.value = l
  localStorage.setItem('language', l)
}

export function t<K extends Text>(text: K, ...[values]: Values<K>): string {
  const s: string = lang.value === 'vi' ? vietnamese[text] : text
  return s.replace(/\{(\w+)\}/g, (_, k: string) => String((values as Record<string, unknown> | undefined)?.[k]))
}

// Dates and numbers follow the language, in the person's own regional form if
// the browser knows one.
const region = () => navigator.languages.find((l) => l.startsWith(lang.value)) ?? { en: 'en-GB', vi: 'vi-VN' }[lang.value]
export const time = (s: string) => new Date(s).toLocaleString(region())
export const count = (n: number) => n.toLocaleString(region())
export const percent = (x: number, digits = 1) =>
  x.toLocaleString(region(), { style: 'percent', minimumFractionDigits: digits, maximumFractionDigits: digits })
export const decimal = (x: number) => x.toLocaleString(region(), { minimumFractionDigits: 1, maximumFractionDigits: 1 })

// The model may carry its labels in other languages.
interface Labelled {
  label: string
  labels?: Record<string, string>
}
export const labelOf = (x: Labelled) => x.labels?.[lang.value] || x.label
// Vietnamese headings carry the label inside the sentence, English ones start with it.
export const headingLabel = (x: Labelled) => (lang.value === 'vi' ? labelOf(x).toLowerCase() : labelOf(x))
