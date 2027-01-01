<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, domainLabel, isAdmin, isSteward, modelOf, useTask, type GoldenDetail, type Link } from './api'
import { labelOf, t, time } from './i18n'
import { say } from './server'

const props = defineProps<{ id: string }>()
const router = useRouter()
const { busy, error, run } = useTask()
const golden = ref<GoldenDetail>()
const editing = ref('')
const value = ref('')
const asked = ref('') // the removal waiting for a second click
const model = computed(() => modelOf(golden.value?.entity_type ?? ''))
const attributes = computed(() => model.value?.attributes ?? [])
const title = computed(() => golden.value?.attributes[attributes.value[0]?.name ?? ''] ?? props.id)

const load = async () => {
  golden.value = await api<GoldenDetail>('GET', `/golden/${props.id}`)
}
const change = (action: () => Promise<unknown>) =>
  run(async () => {
    await action()
    editing.value = asked.value = ''
    await load()
  })
void run(load)

const correction = (name: string) => golden.value?.corrections.find((c) => c.attribute === name)
const path = (name: string) => `/golden/${golden.value?.id}/values/${name}`
function edit(name: string) {
  editing.value = name
  value.value = golden.value?.attributes[name] ?? ''
}
function removeSource(id: number) {
  const last = golden.value?.records.length === 1
  void run(async () => {
    await api('DELETE', `/source-records/${id}`)
    if (last) await router.push(`/d/${golden.value?.entity_type}`)
    else await load()
    asked.value = ''
  })
}
function erase() {
  void run(async () => {
    await api('POST', `/golden/${golden.value?.id}/erase`)
    await router.push(`/d/${golden.value?.entity_type}`)
  })
}
// An incoming link is defined by the domain on its other side.
const linkLabel = (l: Link) => {
  const owner = modelOf(l.incoming ? l.entity_type : (golden.value?.entity_type ?? ''))
  const link = owner?.links?.find((x) => x.name === l.type)
  const label = link ? labelOf(link) : l.type
  return l.incoming ? t('{domain}, {link} this record', { domain: domainLabel(l.entity_type), link: label.toLowerCase() }) : label
}
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <template v-if="golden">
    <h1>{{ title }}</h1>
    <p class="quiet">{{ t('Version {version}, updated {time}. Values in use are highlighted.', { version: golden.version, time: time(golden.updated_at) }) }}</p>
    <div class="card scroll">
      <table>
        <thead>
          <tr>
            <th>{{ t('Attribute') }}</th>
            <th>{{ t('Golden record') }}</th>
            <th v-for="r in golden.records" :key="r.id">{{ r.source }} / {{ r.source_id }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in attributes" :key="a.name">
            <th>{{ labelOf(a) }}</th>
            <td>
              <form v-if="editing === a.name" class="inline" @submit.prevent="change(() => api('PUT', path(a.name), { value }))">
                <input v-model="value" :aria-label="labelOf(a)" required />
                <button class="small" :disabled="busy">{{ t('Save') }}</button>
                <button class="plain small" type="button" @click="editing = ''">{{ t('Cancel') }}</button>
              </form>
              <template v-else>
                <strong>{{ golden.attributes[a.name] }}</strong>
                <button v-if="isSteward" class="link" :aria-label="t('Correct {label}', { label: labelOf(a) })" @click="edit(a.name)">{{ t('Correct') }}</button>
                <div v-if="correction(a.name)" class="quiet">
                  {{ t('Corrected by {name}', { name: say(correction(a.name)?.actor ?? '') }) }}
                  <button v-if="isSteward" class="link" :disabled="busy" @click="change(() => api('DELETE', path(a.name)))">{{ t('Use sources again') }}</button>
                </div>
              </template>
            </td>
            <td v-for="r in golden.records" :key="r.id" :class="{ used: r.attributes[a.name] && golden.provenance[a.name] === r.id }">
              {{ r.attributes[a.name] }}
              <div v-if="r.issues[a.name]" class="error">{{ t('Not used: {reason}', { reason: say(r.issues[a.name] ?? '') }) }}</div>
            </td>
          </tr>
          <tr v-if="isSteward && (isAdmin || golden.records.length > 1)">
            <th></th>
            <td></td>
            <td v-for="r in golden.records" :key="r.id">
              <button v-if="golden.records.length > 1" class="plain small" :disabled="busy" @click="change(() => api('POST', `/source-records/${r.id}/split`))">
                {{ t('Split off') }}
              </button>
              <template v-if="isAdmin">
                <button v-if="asked !== `source ${r.id}`" class="plain small" @click="asked = `source ${r.id}`">{{ t('Delete') }}</button>
                <button v-else class="danger small" :disabled="busy" @click="removeSource(r.id)">{{ t('Delete for good') }}</button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <section v-if="golden.links.length" class="card">
      <h2>{{ t('Links') }}</h2>
      <ul>
        <li v-for="(l, i) in golden.links" :key="i">
          {{ linkLabel(l) }}:
          <RouterLink v-if="l.golden_id" :to="`/golden/${l.golden_id}`">{{ l.name || l.golden_id }}</RouterLink>
          <span v-else class="quiet">{{ l.source }} / {{ l.source_id }} ({{ t('not loaded yet') }})</span>
        </li>
      </ul>
    </section>

    <section class="card">
      <h2>{{ t('History') }}</h2>
      <ol>
        <li v-for="h in golden.history" :key="h.version" :value="h.version">
          {{ say(h.reason) }} <span class="quiet">{{ say(h.actor) }}, {{ time(h.changed_at) }}</span>
        </li>
      </ol>
    </section>

    <section v-if="isAdmin" class="card">
      <h2>{{ t('Personal data requests') }}</h2>
      <p class="actions">
        <a class="button plain" :href="`/api/v1/golden/${golden.id}/export`" download>{{ t('Export everything held') }}</a>
        <button v-if="asked !== 'erase'" class="plain" @click="asked = 'erase'">{{ t('Erase this record') }}</button>
        <template v-else>
          <button class="danger" :disabled="busy" @click="erase">{{ t('Erase for good') }}</button>
          <button class="plain" @click="asked = ''">{{ t('Keep it') }}</button>
        </template>
      </p>
      <p class="quiet">{{ t('Erasing removes the record, its sources and its history. It cannot be undone, and a source that still holds the person will send them again.') }}</p>
    </section>
  </template>
</template>
