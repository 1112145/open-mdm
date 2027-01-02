<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api, isAdmin, isSteward, me, useTask } from './api'
import { assistantName } from './assistants'
import { lang, t } from './i18n'

// An assistant opens this page to ask for permission. The server checks the
// request again when the person has decided.
const route = useRoute()
const query = route.fullPath.slice('/allow?'.length)
const { busy, error, run } = useTask()
const ask = ref<{ assistant: string; host: string; write: boolean; setup: boolean; redirect: string }>()
const computer = computed(() => ask.value?.assistant === 'computer')
const write = ref(false)
const setup = ref(false)
const leaving = ref(false)

function leave(redirect: string) {
  leaving.value = true
  location.assign(redirect)
}
if (query)
  void run(async () => {
    ask.value = await api('GET', `/permission?${query}`)
    if (ask.value?.redirect) leave(ask.value.redirect)
  })
const decide = (allow: boolean) =>
  run(async () => leave((await api<{ redirect: string }>('POST', '/permission', { query, allow, write: write.value, setup: setup.value })).redirect))
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <template v-if="leaving && ask">
    <h1>{{ computer ? t('Going back to the app…') : t('Going back to {name}…', { name: assistantName(ask.assistant) }) }}</h1>
    <p>{{ t('If nothing happens, close this page and look at the page or app where you started.') }}</p>
  </template>
  <template v-else-if="ask">
    <h1>{{ computer ? t('Connect an app on this computer to Open MDM') : t('Connect {name} to Open MDM', { name: assistantName(ask.assistant) }) }}</h1>
    <p>{{ t('It will work with your account, {name}, and will be able to:', { name: me?.name ?? '' }) }}</p>
    <ul>
      <li>{{ t('read golden records, their sources and history, possible duplicates, match quality and reference data') }}</li>
      <li v-if="isSteward">{{ t('see loads and the rows they refused') }}</li>
      <li v-if="isAdmin">{{ t('read the audit log') }}</li>
    </ul>
    <div v-if="ask.write">
      <label class="tick"><input v-model="write" type="checkbox" aria-describedby="write-hint" /><b>{{ t('Let it make changes too') }}</b></label>
      <p id="write-hint" class="quiet">
        {{ t('It can decide on duplicates, split records, correct golden values and map codes. The history shows your name with the assistant.') }}
      </p>
    </div>
    <div v-if="ask.setup">
      <label class="tick"><input v-model="setup" type="checkbox" aria-describedby="setup-hint" /><b>{{ t('Let it set up integrations too') }}</b></label>
      <p id="setup-hint" class="quiet">
        {{
          isAdmin
            ? t('It can check and load records, add code lists, change domains, delete source records, and manage API keys and webhooks. New keys and secrets then appear in the chat.')
            : t('It can check and load records, and add code lists.')
        }}
        {{ t('Tick this only while you connect another system.') }}
      </p>
    </div>
    <p>{{ t('It can never export or erase records, or manage people.') }}</p>
    <p class="notice">
      <b v-if="computer">{{ t('This request comes from an app on this computer. We cannot tell which one it is.') }} </b>
      {{ t('Allow this only if you have just started to connect it yourself. The permission goes to {host}.', { host: ask.host }) }}
      {{ t('What the assistant reads, such as names, phone numbers and email addresses, is sent to the company behind it.') }}
    </p>
    <p class="actions">
      <button :disabled="busy" @click="decide(true)">{{ t('Allow') }}</button>
      <button class="plain" :disabled="busy" @click="decide(false)">{{ t('Do not allow') }}</button>
    </p>
    <p class="quiet">{{ t('You can disconnect it at any time on the page “AI assistants”.') }}</p>
  </template>
  <template v-else-if="!busy">
    <h1>{{ t('Connect an assistant') }}</h1>
    <p v-if="!query">{{ t('Start in the assistant, such as Claude, ChatGPT or Gemini. It then opens this page.') }}</p>
    <p v-else>{{ t('An administrator chooses on the Admin page which assistants and apps people may connect.') }}</p>
    <p><RouterLink :to="`/docs/${lang}/assistants`">{{ t('How to connect an assistant') }}</RouterLink></p>
  </template>
</template>
