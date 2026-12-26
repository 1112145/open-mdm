<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, count, isAdmin, isSteward, percent, useTask, type Compare, type ModelDefinition, type Pair, type Quality } from './api'
import PairTable from './PairTable.vue'

const props = defineProps<{ domain: string }>()
const { busy, error, run } = useTask()
const report = ref<Compare>()
const proposal = ref<Compare>()
const pairs = ref<Pair[]>([])
const left = ref(0)
const notice = ref('')
const base = `/domains/${props.domain}/quality`

async function load() {
  report.value = await api<Compare>('GET', base)
  if (!isSteward.value) return
  const page = await api<{ items: Pair[]; left: number }>('GET', `${base}/pairs?limit=1`)
  pairs.value = page.items
  left.value = page.left
}
void run(load)

const draw = () =>
  run(async () => {
    const { pairs } = await api<{ pairs: number }>('POST', `${base}/sample`)
    notice.value = pairs ? '' : 'No two records are close enough to compare. Load records from a second source first.'
    await load()
  })
const label = (id: number, same: boolean) =>
  run(async () => {
    await api('POST', `/quality/pairs/${id}`, { same })
    await load()
  })
const propose = (how: 'suggest' | 'train') =>
  run(async () => {
    proposal.value = undefined
    proposal.value = await api<Compare>('POST', `${base}/${how}`)
  })
const apply = () =>
  run(async () => {
    const p = proposal.value
    await api('PUT', `/domains/${props.domain}/model`, { model: p?.model as ModelDefinition, based_on: p?.based_on })
    notice.value = 'The new rules are in use. All records are being matched again; follow it under Jobs.'
    proposal.value = undefined
    await load()
  })

const rows: { label: string; get: (q: Quality) => string }[] = [
  { label: 'Automatic merges that are right', get: (q) => percent(q.auto_precision) },
  { label: 'True duplicates merged automatically', get: (q) => percent(q.auto_recall) },
  { label: 'True duplicates merged or sent to a person', get: (q) => percent(q.found) },
  { label: 'Compared pairs sent to a person', get: (q) => percent(q.review_share) },
]
const shown = computed(() => proposal.value ?? report.value)
const rules = computed(() => {
  const g = proposal.value?.model?.matching
  if (!g || g.method === 'statistical') return []
  return [
    ...(g.rules ?? []).map((r) => `${r.attribute}: weight ${r.weight}`),
    `merge from ${g.auto_threshold}, with weight ${g.auto_min_weight} present`,
    `ask a person from ${g.review_threshold}`,
  ]
})
</script>

<template>
  <h1>Match quality</h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>

  <template v-if="shown">
    <p v-if="!shown.current.labelled">Nothing is labelled yet. Label a sample to learn how well the rules work.</p>
    <template v-else>
      <p class="quiet">
        Measured on {{ count(shown.current.labelled) }} {{ proposal ? 'pairs kept aside or labelled' : 'labelled pairs' }}, of which {{ count(shown.current.same) }} are the same.
        Pairs that share no key are never compared and are not counted.
      </p>
      <div class="scroll">
        <table class="narrow">
          <thead>
            <tr>
              <th></th>
              <th class="number">Rules in use</th>
              <th v-if="shown.proposed" class="number">Proposed rules</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in rows" :key="r.label">
              <th>{{ r.label }}</th>
              <td class="number">{{ r.get(shown.current) }}</td>
              <td v-if="shown.proposed" class="number">{{ r.get(shown.proposed) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
    <p v-if="shown.note">{{ shown.note }}</p>
    <template v-if="proposal?.model">
      <ul v-if="rules.length">
        <li v-for="r in rules" :key="r">{{ r }}</li>
      </ul>
      <p v-else>The proposal uses the statistical method, trained on the stored records.</p>
      <button :disabled="busy" @click="apply">Use the proposed rules</button>
      <button class="plain" :disabled="busy" @click="proposal = undefined">Discard</button>
    </template>
  </template>

  <template v-if="isAdmin && !proposal">
    <h2>Improve the rules</h2>
    <p>
      <button class="plain" :disabled="busy" @click="propose('suggest')">Suggest from past decisions</button>
      <button class="plain" :disabled="busy" @click="propose('train')">Train the statistical method</button>
    </p>
    <p class="quiet">Both only propose. Nothing changes until you accept.</p>
  </template>

  <template v-if="isSteward && report">
    <h2>Label a sample</h2>
    <template v-if="pairs[0]">
      <p>Are these two the same? {{ count(left) }} left.</p>
      <PairTable :domain="domain" :pair="pairs[0]" />
      <button :disabled="busy" @click="label(pairs[0].id, true)">Same</button>
      <button :disabled="busy" @click="label(pairs[0].id, false)">Different</button>
      <p class="quiet">Labels only measure the rules. They do not merge or split anything.</p>
    </template>
    <p v-else-if="isAdmin"><button class="plain" :disabled="busy" @click="draw">Draw a new sample</button></p>
    <p v-else>No pairs are waiting. An administrator can draw a new sample.</p>
  </template>
</template>
