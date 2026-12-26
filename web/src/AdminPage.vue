<script setup lang="ts">
import { ref } from 'vue'
import { api, me, time, useTask, type AuditEntry, type Items, type Key, type User, type Webhook } from './api'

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
    secret.value = { what: `Key “${keyName.value}”`, value: key }
    keyName.value = keySource.value = ''
  })
const addHook = () =>
  change(async () => {
    const { secret: value } = await api<{ secret: string }>('POST', '/webhooks', { url: hookURL.value })
    secret.value = { what: 'Signing secret of the webhook', value }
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
    .map(([k, v]) => `${k.replaceAll('_', ' ')}: ${typeof v === 'object' ? JSON.stringify(v) : v}`)
    .join(', ')
</script>

<template>
  <h1>Administration</h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <div v-if="secret" class="notice" role="status">
    <p>{{ secret.what }}. Copy it now; it will not be shown again.</p>
    <p><code>{{ secret.value }}</code></p>
    <button class="plain small" @click="secret = undefined">I have copied it</button>
  </div>

  <h2>People</h2>
  <p v-if="!users.length">Nobody has signed in yet. People appear here after their first sign-in.</p>
  <div v-else class="scroll">
    <table class="narrow">
      <thead>
        <tr><th>Person</th><th>Role</th><th>Last sign-in</th></tr>
      </thead>
      <tbody>
        <tr v-for="u in users" :key="u.id">
          <td>{{ u.email || u.name || `user ${u.id}` }} <span v-if="u.email && u.name" class="quiet">{{ u.name }}</span></td>
          <td>
            <select
              :value="u.role"
              :aria-label="`Role of ${u.email || u.name}`"
              :disabled="busy || (u.email || u.name) === me?.name"
              @change="change(() => api('PUT', `/users/${u.id}/role`, { role: ($event.target as HTMLSelectElement).value }))"
            >
              <option value="">No access</option>
              <option value="viewer">Viewer: read</option>
              <option value="steward">Steward: read, load, decide</option>
              <option value="admin">Administrator: everything</option>
            </select>
          </td>
          <td class="nowrap">{{ time(u.last_login) }}</td>
        </tr>
      </tbody>
    </table>
  </div>

  <h2>API keys</h2>
  <div v-if="keys.length" class="scroll">
    <table class="narrow">
      <thead>
        <tr><th>Key</th><th>May</th><th>Created</th><th>Last used</th><th></th></tr>
      </thead>
      <tbody>
        <tr v-for="k in keys" :key="k.id">
          <td>{{ k.name }}</td>
          <td>{{ k.source ? `load records of ${k.source}` : 'read' }}</td>
          <td>{{ time(k.created_at) }} by {{ k.created_by }}</td>
          <td>{{ k.last_used_at ? time(k.last_used_at) : 'never' }}</td>
          <td>
            <span v-if="k.revoked_at" class="quiet">Revoked</span>
            <button v-else-if="asked !== `key ${k.id}`" class="link" @click="asked = `key ${k.id}`">Revoke</button>
            <button v-else class="danger small" :disabled="busy" @click="change(() => api('DELETE', `/keys/${k.id}`))">Revoke for good</button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <form @submit.prevent="createKey">
    <input v-model.trim="keyName" aria-label="Name of the key" placeholder="Name, such as crm-sync" required />
    <input v-model.trim="keySource" aria-label="Source it may load" placeholder="Source it loads; empty to only read" />
    <button :disabled="busy">Create key</button>
  </form>

  <h2>Webhooks</h2>
  <p class="quiet">Every change of a golden record is sent, in order, as a signed request.</p>
  <div v-if="hooks.length" class="scroll">
    <table class="narrow">
      <thead>
        <tr><th>Address</th><th>State</th><th></th></tr>
      </thead>
      <tbody>
        <tr v-for="w in hooks" :key="w.id">
          <td>{{ w.url }}</td>
          <td>
            {{ w.active ? 'On' : 'Off' }}
            <div v-if="w.failures" class="error">{{ w.failures }} failed attempts: {{ w.last_error }}</div>
          </td>
          <td>
            <button class="link" :disabled="busy" @click="change(() => api('PUT', `/webhooks/${w.id}`, { active: !w.active }))">
              {{ w.active ? 'Turn off' : 'Turn on' }}
            </button>
            <button v-if="asked !== `hook ${w.id}`" class="link" @click="asked = `hook ${w.id}`">Delete</button>
            <button v-else class="danger small" :disabled="busy" @click="change(() => api('DELETE', `/webhooks/${w.id}`))">Delete for good</button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <form @submit.prevent="addHook">
    <input v-model.trim="hookURL" type="url" aria-label="Address" placeholder="https://example.com/mdm" required />
    <button :disabled="busy">Add webhook</button>
  </form>

  <h2>Audit log</h2>
  <div class="scroll">
    <table>
      <thead>
        <tr><th>When</th><th>Who</th><th>What</th><th>Record</th><th>Details</th></tr>
      </thead>
      <tbody>
        <tr v-for="a in audit" :key="a.id">
          <td class="nowrap">{{ time(a.at) }}</td>
          <td>{{ a.actor }}</td>
          <td>{{ a.action }}</td>
          <td><RouterLink v-if="a.golden_id" :to="`/golden/${a.golden_id}`">{{ a.entity_type }}</RouterLink><template v-else>{{ a.entity_type }}</template></td>
          <td>{{ details(a.details) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <button v-if="more" class="plain" :disabled="busy" @click="older">Load older</button>
</template>
