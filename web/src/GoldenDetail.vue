<script setup lang="ts">
import { computed, ref } from 'vue'
import { getGolden, message, models, split, time, type GoldenDetail } from './api'

const props = defineProps<{ id: string }>()
const golden = ref<GoldenDetail>()
const busy = ref(false)
const error = ref('')
const attributes = computed(() => models.value.find((m) => m.name === golden.value?.entity_type)?.attributes ?? [])

async function run(action?: () => Promise<unknown>) {
  busy.value = true
  error.value = ''
  try {
    await action?.()
    golden.value = await getGolden(props.id)
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
void run()
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <template v-if="golden">
    <h1>{{ golden.attributes[attributes[0]?.name ?? ''] ?? golden.id }}</h1>
    <p class="quiet">Version {{ golden.version }}, updated {{ time(golden.updated_at) }}. Values in use are highlighted.</p>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>Attribute</th>
            <th>Golden record</th>
            <th v-for="r in golden.records" :key="r.id">{{ r.source }} / {{ r.source_id }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in attributes" :key="a.name">
            <th>{{ a.label }}</th>
            <td><strong>{{ golden.attributes[a.name] }}</strong></td>
            <td v-for="r in golden.records" :key="r.id" :class="{ used: golden.provenance[a.name] === r.id }">
              {{ r.attributes[a.name] }}
            </td>
          </tr>
          <tr v-if="golden.records.length > 1">
            <th></th>
            <td></td>
            <td v-for="r in golden.records" :key="r.id">
              <button :disabled="busy" @click="run(() => split(r.id))">Split off</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <h2>History</h2>
    <ol>
      <li v-for="h in golden.history" :key="h.version" :value="h.version">
        {{ h.reason }} <span class="quiet">{{ time(h.changed_at) }}</span>
      </li>
    </ol>
  </template>
</template>
