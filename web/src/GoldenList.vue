<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, message, modelOf, type Golden } from './api'
import HelpLink from './HelpLink.vue'
import { headingLabel, labelOf, t, time } from './i18n'

const props = defineProps<{ domain: string }>()
const model = computed(() => modelOf(props.domain))
const query = ref('')
const items = ref<Golden[]>([])
const next = ref('')
const loading = ref(false)
const error = ref('')
let latest = 0

async function load(more = false) {
  const call = ++latest
  loading.value = true
  error.value = ''
  try {
    const q = new URLSearchParams({ q: query.value, after: more ? next.value : '' })
    const page = await api<{ items: Golden[]; next: string }>('GET', `/domains/${props.domain}/golden?${q}`)
    if (call !== latest) return // a newer search has started
    items.value = more ? [...items.value, ...page.items] : page.items
    next.value = page.next
  } catch (e) {
    if (call === latest) error.value = message(e)
  } finally {
    if (call === latest) loading.value = false
  }
}
void load()
</script>

<template>
  <h1>{{ t('{label} records', { label: model ? headingLabel(model) : domain }) }} <HelpLink page="introduction" /></h1>
  <form role="search" @submit.prevent="load()">
    <input v-model="query" type="search" :aria-label="t('Search')" :placeholder="t('Search any value')" />
    <button>{{ t('Search') }}</button>
  </form>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-else-if="!items.length">{{ loading ? t('Loading…') : t('No records found.') }}</p>
  <div v-else class="card scroll">
    <table>
      <thead>
        <tr>
          <th v-for="a in model?.attributes" :key="a.name">{{ labelOf(a) }}</th>
          <th class="number">{{ t('Sources') }}</th>
          <th>{{ t('Updated') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="g in items" :key="g.id">
          <td v-for="(a, i) in model?.attributes" :key="a.name">
            <RouterLink v-if="i === 0" :to="`/golden/${g.id}`">{{ g.attributes[a.name] ?? g.id }}</RouterLink>
            <template v-else>{{ g.attributes[a.name] }}</template>
          </td>
          <td class="number">{{ g.source_count }}</td>
          <td class="nowrap">{{ time(g.updated_at) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <button v-if="next" class="plain" :disabled="loading" @click="load(true)">{{ t('Load more') }}</button>
</template>
