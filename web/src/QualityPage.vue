<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, isAdmin, isSteward, loadModels, useTask, type Compare, type ModelDefinition, type Pair, type Quality } from './api'
import HelpLink from './HelpLink.vue'
import { count, percent, t, type Plain } from './i18n'
import PairTable from './PairTable.vue'
import { say } from './server'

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
    notice.value = pairs ? '' : t('No two records are close enough to compare. Load records from a second source first.')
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
    await loadModels()
    notice.value = t('The new rules are in use. All records are being matched again; follow it under Jobs.')
    proposal.value = undefined
    await load()
  })

const rows: { label: Plain; get: (q: Quality) => string }[] = [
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
    ...(g.rules ?? []).map((r) => t('{attribute}: weight {weight}', { attribute: r.attribute, weight: count(r.weight) })),
    t('merge from {score}, with weight {weight} present', { score: count(g.auto_threshold), weight: count(g.auto_min_weight) }),
    t('ask a person from {score}', { score: count(g.review_threshold) }),
  ]
})
</script>

<template>
  <h1>{{ t('Match quality') }} <HelpLink page="configuring" section="measure-the-rules" /></h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>

  <section v-if="shown" class="card">
    <p v-if="!shown.current.labelled">{{ t('Nothing is labelled yet. Label a sample to learn how well the rules work.') }}</p>
    <template v-else>
      <p class="quiet">
        {{
          t('Measured on {pairs} labelled pairs, of which {same} are the same. Pairs that share no key are never compared and are not counted.', {
            pairs: count(shown.current.labelled),
            same: count(shown.current.same),
          })
        }}
      </p>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th></th>
              <th class="number">{{ t('Rules in use') }}</th>
              <th v-if="shown.proposed" class="number">{{ t('Proposed rules') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in rows" :key="r.label">
              <th>{{ t(r.label) }}</th>
              <td class="number">{{ r.get(shown.current) }}</td>
              <td v-if="shown.proposed" class="number">{{ r.get(shown.proposed) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
    <p v-if="shown.note">{{ say(shown.note) }}</p>
    <template v-if="proposal?.model">
      <ul v-if="rules.length">
        <li v-for="r in rules" :key="r">{{ r }}</li>
      </ul>
      <p v-else>{{ t('The proposal uses the statistical method, trained on the stored records.') }}</p>
      <p class="actions">
        <button :disabled="busy" @click="apply">{{ t('Use the proposed rules') }}</button>
        <button class="plain" :disabled="busy" @click="proposal = undefined">{{ t('Discard') }}</button>
      </p>
    </template>
  </section>

  <section v-if="isAdmin && !proposal" class="card">
    <h2>{{ t('Improve the rules') }}</h2>
    <p class="actions">
      <button class="plain" :disabled="busy" @click="propose('suggest')">{{ t('Suggest from past decisions') }}</button>
      <button class="plain" :disabled="busy" @click="propose('train')">{{ t('Train the statistical method') }}</button>
    </p>
    <p class="quiet">{{ t('Both only propose. Nothing changes until you accept.') }}</p>
  </section>

  <section v-if="isSteward && report" class="card">
    <h2>{{ t('Label a sample') }}</h2>
    <template v-if="pairs[0]">
      <p>{{ t('Are these two the same? {n} left.', { n: count(left) }) }}</p>
      <PairTable :domain="domain" :pair="pairs[0]" />
      <p class="actions">
        <button :disabled="busy" @click="label(pairs[0].id, true)">{{ t('Same') }}</button>
        <button :disabled="busy" @click="label(pairs[0].id, false)">{{ t('Different') }}</button>
      </p>
      <p class="quiet">{{ t('Labels only measure the rules. They do not merge or split anything.') }}</p>
    </template>
    <p v-else-if="isAdmin"><button class="plain" :disabled="busy" @click="draw">{{ t('Draw a new sample') }}</button></p>
    <p v-else>{{ t('No pairs are waiting. An administrator can draw a new sample.') }}</p>
  </section>
</template>
