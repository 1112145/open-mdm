<script setup lang="ts">
import { computed, ref } from 'vue'
import { decide, listReviews, message, models, type Review } from './api'

const props = defineProps<{ domain: string }>()
const attributes = computed(() => models.value.find((m) => m.name === props.domain)?.attributes ?? [])
const items = ref<Review[]>()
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
    items.value = (await listReviews(props.domain)).items
  } catch (e) {
    error.value = message(e)
  }
  busy.value = false
}
void run()
</script>

<template>
  <h1>Possible duplicates</h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="items && !items.length">Nothing to review.</p>
  <article v-for="r in items" :key="r.id">
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>{{ Math.round(r.score * 100) }}% match</th>
            <th>{{ r.a.source }} / {{ r.a.source_id }}</th>
            <th>{{ r.b.source }} / {{ r.b.source_id }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in attributes" :key="a.name">
            <th>{{ a.label }}</th>
            <td>{{ r.a.attributes[a.name] }}</td>
            <td>{{ r.b.attributes[a.name] }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <button :disabled="busy" @click="run(() => decide(r.id, 'merge'))">Same, merge</button>
    <button :disabled="busy" class="plain" @click="run(() => decide(r.id, 'reject'))">Different, keep apart</button>
  </article>
</template>
