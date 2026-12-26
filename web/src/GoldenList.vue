<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, message, modelOf, time, type Golden } from './api'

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
  <h1>{{ model?.label ?? domain }} records</h1>
  <form role="search" @submit.prevent="load()">
    <input v-model="query" type="search" aria-label="Search" placeholder="Search any value" />
    <button>Search</button>
  </form>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-else-if="!items.length">{{ loading ? 'Loading…' : 'No records found.' }}</p>
  <div v-else class="scroll">
    <table>
      <thead>
        <tr>
          <th v-for="a in model?.attributes" :key="a.name">{{ a.label }}</th>
          <th class="number">Sources</th>
          <th>Updated</th>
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
  <button v-if="next" :disabled="loading" @click="load(true)">Load more</button>
</template>
