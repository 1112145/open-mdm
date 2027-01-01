<script setup lang="ts">
import { ref } from 'vue'
import { api, me, domainLabel, useTask, type AuditEntry, type Items, type Key, type User, type Webhook } from './api'
import AssistantSettings from './AssistantSettings.vue'
import HelpLink from './HelpLink.vue'
import { t, time } from './i18n'
import { say } from './server'

const { busy, error, run } = useTask()
const users = ref<User[]>([])
const keys = ref<Key[]>([])
const hooks = ref<Webhook[]>([])
const audit = ref<AuditEntry[]>([])
const more = ref(false)
const secret = ref<{ what: string; value: string }>()
const keyName = ref('')
const keySource = ref('')
const hookURL = ref('')
const asked = ref('')

async function load() {
  const [u, k, h, a] = await Promise.all([
    api<Items<User>>('GET', '/users'),
    api<Items<Key>>('GET', '/keys'),
    api<Items<Webhook>>('GET', '/webhooks'),
    api<Items<AuditEntry>>('GET', '/audit'),
  ])
  users.value = u.items
  keys.value = k.items
  hooks.value = h.items
  audit.value = a.items
  more.value = a.items.length === 50
}
const change = (action: () => Promise<unknown>) =>
  run(async () => {
    asked.value = ''
    try {
      await action()
    } finally {
      await load()
    }
  })
void run(load)

const createKey = () =>
  change(async () => {
    const { key } = await api<{ key: string }>('POST', '/keys', { name: keyName.value, source: keySource.value })
    secret.value = { what: t('Key “{name}”', { name: keyName.value }), value: key }
    keyName.value = keySource.value = ''
  })
const addHook = () =>
  change(async () => {
    const { secret: value } = await api<{ secret: string }>('POST', '/webhooks', { url: hookURL.value })
    secret.value = { what: t('Signing secret of the webhook'), value }
    hookURL.value = ''
  })
const older = () =>
  run(async () => {
    const { items } = await api<Items<AuditEntry>>('GET', `/audit?before=${audit.value.at(-1)?.id}`)
    audit.value.push(...items)
    more.value = items.length === 50
  })
const details = (d: AuditEntry['details']) =>
  Object.entries(d ?? {})
    .map(([k, v]) => `${say(k.replaceAll('_', ' '))}: ${typeof v === 'object' ? JSON.stringify(v) : v}`)
    .join(', ')
</script>

<template>
  <h1>{{ t('Administration') }} <HelpLink page="using" section="administer" /></h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <div v-if="secret" class="notice" role="status">
    <p>{{ t('{what}. Copy it now; it will not be shown again.', { what: secret.what }) }}</p>
    <p><code>{{ secret.value }}</code></p>
    <button class="plain small" @click="secret = undefined">{{ t('I have copied it') }}</button>
  </div>

  <section class="card">
    <h2>{{ t('People') }}</h2>
    <p v-if="!users.length">{{ t('Nobody has signed in yet. People appear here after their first sign-in.') }}</p>
    <div v-else class="scroll">
      <table>
        <thead>
          <tr><th>{{ t('Person') }}</th><th>{{ t('Role') }}</th><th>{{ t('Last sign-in') }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="u in users" :key="u.id">
            <td>{{ u.email || u.name || t('user {id}', { id: u.id }) }} <span v-if="u.email && u.name" class="quiet">{{ u.name }}</span></td>
            <td>
              <select
                :value="u.role"
                :aria-label="t('Role of {name}', { name: u.email || u.name })"
                :disabled="busy || (u.email || u.name) === me?.name"
                @change="change(() => api('PUT', `/users/${u.id}/role`, { role: ($event.target as HTMLSelectElement).value }))"
              >
                <option value="">{{ t('No access') }}</option>
                <option value="viewer">{{ t('Viewer: read') }}</option>
                <option value="steward">{{ t('Steward: read, load, decide') }}</option>
                <option value="admin">{{ t('Administrator: everything') }}</option>
              </select>
            </td>
            <td class="nowrap">{{ time(u.last_login) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>

  <section class="card">
    <h2>{{ t('API keys') }}</h2>
    <div v-if="keys.length" class="scroll">
      <table>
        <thead>
          <tr><th>{{ t('Key') }}</th><th>{{ t('May') }}</th><th>{{ t('Created') }}</th><th>{{ t('Last used') }}</th><th></th></tr>
        </thead>
        <tbody>
          <tr v-for="k in keys" :key="k.id">
            <td>{{ k.name }}</td>
            <td>{{ k.source ? t('load records of {source}', { source: k.source }) : t('read') }}</td>
            <td>{{ t('{time} by {name}', { time: time(k.created_at), name: k.created_by }) }}</td>
            <td>{{ k.last_used_at ? time(k.last_used_at) : t('never') }}</td>
            <td>
              <span v-if="k.revoked_at" class="quiet">{{ t('Revoked') }}</span>
              <button v-else-if="asked !== `key ${k.id}`" class="link" @click="asked = `key ${k.id}`">{{ t('Revoke') }}</button>
              <button v-else class="danger small" :disabled="busy" @click="change(() => api('DELETE', `/keys/${k.id}`))">{{ t('Revoke for good') }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <form @submit.prevent="createKey">
      <input v-model.trim="keyName" :aria-label="t('Name of the key')" :placeholder="t('Name, such as crm-sync')" required />
      <input v-model.trim="keySource" :aria-label="t('Source it may load')" :placeholder="t('Source it loads; empty to only read')" />
      <button :disabled="busy">{{ t('Create key') }}</button>
    </form>
  </section>

  <section class="card">
    <h2>{{ t('Webhooks') }}</h2>
    <p class="quiet">{{ t('Every change of a golden record is sent, in order, as a signed request.') }}</p>
    <div v-if="hooks.length" class="scroll">
      <table>
        <thead>
          <tr><th>{{ t('Address') }}</th><th>{{ t('State') }}</th><th></th></tr>
        </thead>
        <tbody>
          <tr v-for="w in hooks" :key="w.id">
            <td>{{ w.url }}</td>
            <td>
              {{ w.active ? t('On') : t('Off') }}
              <div v-if="w.failures" class="error">{{ t('{n} failed attempts: {error}', { n: w.failures, error: say(w.last_error) }) }}</div>
            </td>
            <td>
              <button class="link" :disabled="busy" @click="change(() => api('PUT', `/webhooks/${w.id}`, { active: !w.active }))">
                {{ w.active ? t('Turn off') : t('Turn on') }}
              </button>
              <button v-if="asked !== `hook ${w.id}`" class="link" @click="asked = `hook ${w.id}`">{{ t('Delete') }}</button>
              <button v-else class="danger small" :disabled="busy" @click="change(() => api('DELETE', `/webhooks/${w.id}`))">{{ t('Delete for good') }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <form @submit.prevent="addHook">
      <input v-model.trim="hookURL" type="url" :aria-label="t('Address')" placeholder="https://example.com/mdm" required />
      <button :disabled="busy">{{ t('Add webhook') }}</button>
    </form>
  </section>

  <AssistantSettings @changed="run(load)" />

  <section class="card">
    <h2>{{ t('Audit log') }}</h2>
    <div class="scroll">
      <table>
        <thead>
          <tr><th>{{ t('When') }}</th><th>{{ t('Who') }}</th><th>{{ t('What') }}</th><th>{{ t('Record') }}</th><th>{{ t('Details') }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="a in audit" :key="a.id">
            <td class="nowrap">{{ time(a.at) }}</td>
            <td>{{ say(a.actor) }}</td>
            <td>{{ say(a.action) }}</td>
            <td><RouterLink v-if="a.golden_id" :to="`/golden/${a.golden_id}`">{{ domainLabel(a.entity_type) }}</RouterLink><template v-else>{{ domainLabel(a.entity_type) }}</template></td>
            <td>{{ details(a.details) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="more" class="actions"><button class="plain" :disabled="busy" @click="older">{{ t('Load older') }}</button></p>
  </section>
</template>
