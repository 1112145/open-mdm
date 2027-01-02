<script setup lang="ts">
import { ref } from 'vue'
import { api, useTask } from './api'
import { assistantName, assistants, type Assistant } from './assistants'
import CopyField from './CopyField.vue'
import HelpLink from './HelpLink.vue'
import { t, time, type Plain } from './i18n'

interface Settings {
  address: string
  allowed: string[]
  write: boolean
  setup: boolean
  apps: { id: number; name: string; client_id: string; redirect_uri: string; created_at: string }[]
}
// The audit log on the same page shows every change.
const emit = defineEmits<{ changed: [] }>()
const { busy, error, run } = useTask()
const settings = ref<Settings>()
const allowed = ref<string[]>([])
const write = ref(false)
const setup = ref(false)
const saved = ref(false)
const name = ref('')
const redirect = ref('')
const made = ref<{ client_id: string; secret: string }>()
const asked = ref(0)

const hints: Record<Assistant, Plain> = {
  claude: 'On the web and in the apps, by Anthropic',
  chatgpt: 'On the web and in the apps, by OpenAI',
  gemini: 'The Gemini app and Antigravity, by Google',
  computer: 'Such as Claude Code or Gemini CLI. open-mdm cannot tell these programs apart, so allow them only if people need them.',
}

async function load() {
  settings.value = await api<Settings>('GET', '/assistants')
  allowed.value = [...settings.value.allowed]
  write.value = settings.value.write
  setup.value = settings.value.setup
}
void run(load)
const change = (action: () => Promise<unknown>) =>
  run(async () => {
    asked.value = 0
    await action()
    await load()
    emit('changed')
  })
const save = async () => {
  saved.value = await change(() => api('PUT', '/assistants', { allowed: allowed.value, write: write.value, setup: setup.value }))
}
const add = () =>
  change(async () => {
    made.value = await api('POST', '/assistants/apps', { name: name.value, redirect_uri: redirect.value })
    name.value = redirect.value = ''
  })
</script>

<template>
  <section class="card">
    <h2>{{ t('AI assistants') }} <HelpLink page="assistants" section="turn-it-on" /></h2>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="settings && !settings.address">
      {{ t('Assistants work for a person, so they need sign-in. Set it up first, as the deployment guide explains.') }}
    </p>
    <template v-else-if="settings">
      <p>{{ t('People can connect their own AI assistant. It works with their account, sees only what they may see, and each person decides for themselves.') }}</p>
      <form class="stack wide" @submit.prevent="save" @change="saved = false">
        <fieldset>
          <legend>{{ t('Assistants that people may connect') }}</legend>
          <div v-for="a in assistants" :key="a">
            <label class="tick"><input v-model="allowed" type="checkbox" :value="a" :aria-describedby="`hint-${a}`" /><b>{{ assistantName(a) }}</b></label>
            <p :id="`hint-${a}`" class="hint">{{ t(hints[a]) }}</p>
          </div>
        </fieldset>
        <label class="tick"><input v-model="write" type="checkbox" aria-describedby="hint-write" /><b>{{ t('Let assistants make changes') }}</b></label>
        <p id="hint-write" class="hint">
          {{ t('Stewards can then let an assistant decide on duplicates, split records, correct values and map codes. Each of them chooses this again when they connect. Without it, assistants only read.') }}
        </p>
        <label class="tick"><input v-model="setup" type="checkbox" aria-describedby="hint-setup" /><b>{{ t('Let assistants set up integrations') }}</b></label>
        <p id="hint-setup" class="hint">
          {{ t('Stewards can then let an assistant load records and add code lists. Administrators can also let it change domains, delete source records, and create API keys and webhooks, which open your data to other systems. Turn it on while you connect a system, and off again afterwards.') }}
        </p>
        <p class="notice">
          {{ t('What an assistant reads is sent to the company behind it. Golden records hold personal data, so check first that this fits your rules and the law.') }}
        </p>
        <button :disabled="busy">{{ t('Save') }}</button>
        <p v-if="saved" role="status">{{ t('Saved.') }}</p>
      </form>
      <CopyField v-if="settings.allowed.length || settings.apps.length" :label="t('Address for assistants')" :value="`${settings.address}/mcp`" />

      <details :open="settings.apps.length > 0 || undefined">
        <summary>{{ t('Other apps') }}</summary>
        <p class="quiet">{{ t('For assistants that need a client ID and a secret, such as Gemini Enterprise, and for apps on the internet that are not in the list.') }}</p>
        <div v-if="made" class="notice" role="status">
          <p>{{ t('Enter these values in the app. The secret will not be shown again.') }}</p>
          <CopyField :label="t('Client ID')" :value="made.client_id" />
          <CopyField :label="t('Client secret')" :value="made.secret" />
          <CopyField :label="t('Authorization URL')" :value="`${settings.address}/oauth/authorize`" />
          <CopyField :label="t('Token URL')" :value="`${settings.address}/oauth/token`" />
          <CopyField :label="t('Scopes')" :value="['mdm.read', settings.write && 'mdm.write', settings.setup && 'mdm.setup'].filter(Boolean).join(' ')" />
          <button class="plain small" @click="made = undefined">{{ t('I have copied it') }}</button>
        </div>
        <div v-if="settings.apps.length" class="scroll">
          <table>
            <thead>
              <tr><th>{{ t('App') }}</th><th>{{ t('Client ID') }}</th><th>{{ t('Redirect URI') }}</th><th>{{ t('Created') }}</th><th></th></tr>
            </thead>
            <tbody>
              <tr v-for="a in settings.apps" :key="a.id">
                <td>{{ a.name }}</td>
                <td class="nowrap">{{ a.client_id }}</td>
                <td><code>{{ a.redirect_uri }}</code></td>
                <td class="nowrap">{{ time(a.created_at) }}</td>
                <td>
                  <button v-if="asked !== a.id" class="link" @click="asked = a.id">{{ t('Delete') }}</button>
                  <button v-else class="danger small" :disabled="busy" @click="change(() => api('DELETE', `/assistants/apps/${a.id}`))">{{ t('Delete and end its connections') }}</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <form @submit.prevent="add">
          <input v-model.trim="name" :aria-label="t('Name of the app')" :placeholder="t('Name of the app')" maxlength="200" required />
          <input v-model.trim="redirect" type="url" :aria-label="t('Redirect URI')" :placeholder="t('Redirect URI, as the app shows it')" maxlength="500" required />
          <button :disabled="busy">{{ t('Add app') }}</button>
        </form>
      </details>
    </template>
  </section>
</template>
