<script setup lang="ts">
import { ref } from 'vue'
import { api, isSteward, message, type Items, type Pair } from './api'
import HelpLink from './HelpLink.vue'
import { t } from './i18n'
import PairTable from './PairTable.vue'

const props = defineProps<{ domain: string }>()
const items = ref<Pair[]>()
const busy = ref(false)
const error = ref('')

async function run(action?: () => Promise<unknown>) {
  busy.value = true
  error.value = ''
  try {
    await action?.()
  } catch (e) {
    error.value = message(e)
  }
  // Reload even after a failure: someone else may have decided the pair.
  try {
    items.value = (await api<Items<Pair>>('GET', `/domains/${props.domain}/reviews`)).items
  } catch (e) {
    error.value = message(e)
  }
  busy.value = false
}
const decide = (id: number, decision: 'merge' | 'reject') => run(() => api('POST', `/reviews/${id}`, { decision }))
void run()
</script>

<template>
  <h1>{{ t('Possible duplicates') }} <HelpLink page="using" section="decide-on-possible-duplicates" /></h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="items && !items.length">{{ t('Nothing to review.') }}</p>
  <article v-for="r in items" :key="r.id" class="card">
    <PairTable :domain="domain" :pair="r" explain />
    <p v-if="isSteward" class="actions">
      <button :disabled="busy" @click="decide(r.id, 'merge')">{{ t('Same, merge') }}</button>
      <button :disabled="busy" class="plain" @click="decide(r.id, 'reject')">{{ t('Different, keep apart') }}</button>
    </p>
  </article>
</template>
