<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, isAdmin, isSteward, useTask, type Items } from './api'
import { assistantName, assistants, claudeLink, steps } from './assistants'
import CopyField from './CopyField.vue'
import HelpLink from './HelpLink.vue'
import { lang, t, time, type Plain } from './i18n'

interface Connection {
  id: number
  assistant: string
  write: boolean
  setup: boolean
  used_at: string
}
const { busy, error, run } = useTask()
const mine = ref<Items<Connection> & { address: string; allowed: string[] }>()
const asked = ref(0)
const allowed = computed(() => assistants.filter((a) => mine.value?.allowed.includes(a)))

const load = async () => (mine.value = await api('GET', '/my/assistants'))
void run(load)
const disconnect = (c: Connection) =>
  run(async () => {
    asked.value = 0
    await api('DELETE', `/my/assistants/${c.id}`)
    await load()
  })

function may(c: Connection) {
  const last = { time: time(c.used_at) }
  if (c.write && c.setup) return t('May read, make changes and set up integrations. Last used {time}', last)
  if (c.setup) return t('May read and set up integrations. Last used {time}', last)
  return t(c.write ? 'May read and make changes. Last used {time}' : 'May only read. Last used {time}', last)
}

const questions = computed<Plain[]>(() => [
  'Who is the customer with the phone number 090 123 4567, and which systems know them?',
  'Show me the ten pairs that are most likely duplicates and explain each.',
  ...(isSteward.value
    ? (['Why were rows refused in the last load, and how do I fix them?', 'Suggest a standard code for each code that has no mapping.'] as const)
    : []),
  ...(isAdmin.value ? (['Who corrected values this week?', 'Our CRM should send its customers here. Check these three records first, then tell me how to connect it.'] as const) : []),
])
</script>

<template>
  <h1>{{ t('AI assistants') }} <HelpLink page="assistants" /></h1>
  <p>{{ t('Ask Claude, ChatGPT or Gemini about your records. The assistant works with your account and sees only what you may see here.') }}</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <template v-if="mine">
    <section v-if="mine.address" class="card">
      <h2>{{ t('Connect an assistant') }}</h2>
      <CopyField :label="t('Address for assistants')" :value="mine.address" />
      <p class="quiet">{{ t('Add this address in your assistant. Open MDM then opens, and you decide what the assistant may do.') }}</p>
      <p class="actions">
        <a v-if="allowed.includes('claude')" class="button" :href="claudeLink(mine.address)" target="_blank" rel="noopener">{{ t('Add to Claude') }}</a>
        <RouterLink v-for="a in allowed" :key="a" class="button plain" :to="{ path: `/docs/${lang}/assistants`, hash: `#${steps[a]}` }">{{
          a === 'computer' ? t('Steps for other apps') : t('Steps for {name}', { name: assistantName(a) })
        }}</RouterLink>
      </p>
    </section>
    <p v-else class="card">
      {{ t('An administrator has not turned on AI assistants yet.') }}
      <RouterLink v-if="isAdmin" to="/admin">{{ t('Open the settings') }}</RouterLink>
    </p>

    <section class="card">
      <h2>{{ t('Your connections') }}</h2>
      <p v-if="!mine.items.length">{{ t('You have not connected an assistant.') }}</p>
      <template v-else>
        <div class="scroll">
          <table>
            <tbody>
              <tr v-for="c in mine.items" :key="c.id">
                <td>
                  <b>{{ assistantName(c.assistant) }}</b>
                  <div class="quiet">{{ may(c) }}</div>
                </td>
                <td class="number nowrap">
                  <button v-if="asked !== c.id" class="link" @click="asked = c.id">{{ t('Disconnect') }}</button>
                  <button v-else class="danger small" :disabled="busy" @click="disconnect(c)">{{ t('Disconnect now') }}</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="quiet">{{ t('A connection also ends after 30 days without use, and 30 days after your last sign-in here.') }}</p>
      </template>
    </section>

    <section class="card">
      <h2>{{ t('What you can ask') }}</h2>
      <ul>
        <li v-for="q in questions" :key="q">{{ t(q) }}</li>
      </ul>
      <p class="quiet">{{ t('Assistants can make mistakes. Check important answers in the record itself.') }}</p>
    </section>
  </template>
</template>
