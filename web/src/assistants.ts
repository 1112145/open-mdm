import { t } from './i18n'

// The assistants that the server knows, in the order of internal/oauth.
export const assistants = ['claude', 'chatgpt', 'gemini', 'computer'] as const
export type Assistant = (typeof assistants)[number]

// Apps that an administrator has added go by their own name.
export function assistantName(id: string) {
  const names: Record<string, string> = { claude: 'Claude', chatgpt: 'ChatGPT', gemini: 'Gemini', computer: t('App on a computer') }
  return Object.hasOwn(names, id) ? names[id]! : id
}

// The section of the guide with the steps, by its English heading.
export const steps: Record<Assistant, string> = { claude: 'claude', chatgpt: 'chatgpt', gemini: 'gemini', computer: 'other-apps' }

// A page of Claude where the name and the address are filled in.
export const claudeLink = (address: string) =>
  `https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Open%20MDM&connectorUrl=${encodeURIComponent(address)}`
