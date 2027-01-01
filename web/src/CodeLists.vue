<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, isSteward, useTask, type CodeList, type Items } from './api'
import HelpLink from './HelpLink.vue'
import { count, t } from './i18n'

const { busy, error, run } = useTask()
const lists = ref<CodeList[]>()
const open = ref<CodeList>()
const isNew = ref(false)
const notice = ref('')
const unmapped = computed(
  () => open.value?.unmapped.filter((u) => !open.value?.mappings.some((m) => m.source === u.source && m.source_code === u.source_code)) ?? [],
)

const load = async () => {
  lists.value = (await api<Items<CodeList>>('GET', '/code-lists')).items
}
void run(load)

function edit(l?: CodeList) {
  notice.value = ''
  isNew.value = !l
  open.value = l ? JSON.parse(JSON.stringify(l)) : { name: '', label: '', codes: [{ code: '', label: '' }], mappings: [], unmapped: [] }
}
const save = () =>
  run(async () => {
    const l = open.value
    if (!l) return
    if (isNew.value && lists.value?.some((x) => x.name === l.name)) throw new Error(t('There is already a list called "{name}".', { name: l.name }))
    await api('PUT', `/code-lists/${encodeURIComponent(l.name)}`, { label: l.label, codes: l.codes, mappings: l.mappings })
    notice.value = t('Saved. Records that use this list are being updated.')
    open.value = undefined
    await load()
  })
</script>

<template>
  <h1>{{ t('Reference data') }} <HelpLink page="configuring" section="reference-data" /></h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>
  <template v-if="!open">
    <p v-if="lists && !lists.length">{{ t('No code lists yet. A list holds the standard codes, such as countries, and how each source writes them.') }}</p>
    <div v-else-if="lists" class="card scroll">
      <table>
        <thead>
          <tr>
            <th>{{ t('List') }}</th>
            <th class="number">{{ t('Codes') }}</th>
            <th class="number">{{ t('Mappings') }}</th>
            <th class="number">{{ t('Codes without a mapping') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="l in lists" :key="l.name">
            <td><button class="link" @click="edit(l)">{{ l.label }}</button></td>
            <td class="number">{{ l.codes.length }}</td>
            <td class="number">{{ l.mappings.length }}</td>
            <td class="number">{{ l.unmapped.length }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="isSteward"><button @click="edit()">{{ t('New code list') }}</button></p>
  </template>

  <form v-else class="stack wide" @submit.prevent="save">
    <fieldset class="bare" :disabled="!isSteward">
      <section class="card">
        <div class="row">
          <label>{{ t('Label') }} <input v-model.trim="open.label" required /></label>
          <label>{{ t('Name in the model') }} <input v-model.trim="open.name" required pattern="[a-z][a-z0-9_]*" :disabled="!isNew" /></label>
        </div>
      </section>
      <section class="card">
        <h2>{{ t('Standard codes') }}</h2>
        <div v-for="(c, i) in open.codes" :key="i" class="row">
          <label>{{ t('Code') }} <input v-model.trim="c.code" required /></label>
          <label>{{ t('Meaning') }} <input v-model.trim="c.label" /></label>
          <button type="button" class="link" @click="open.codes.splice(i, 1)">{{ t('Remove') }}</button>
        </div>
        <p><button type="button" class="plain" @click="open.codes.push({ code: '', label: '' })">{{ t('Add code') }}</button></p>
      </section>
      <section class="card">
        <h2>{{ t('How sources write them') }}</h2>
        <p class="quiet">{{ t('A source that already sends the standard code needs no mapping.') }}</p>
        <div v-for="(m, i) in open.mappings" :key="i" class="row">
          <label>{{ t('Source') }} <input v-model.trim="m.source" required /></label>
          <label>{{ t('Its code') }} <input v-model.trim="m.source_code" required /></label>
          <label>
            {{ t('Standard code') }}
            <select v-model="m.code" required>
              <option value="" disabled>{{ t('Choose') }}</option>
              <option v-for="c in open.codes" :key="c.code" :value="c.code">{{ c.code }} {{ c.label }}</option>
            </select>
          </label>
          <button type="button" class="link" @click="open.mappings.splice(i, 1)">{{ t('Remove') }}</button>
        </div>
        <p><button type="button" class="plain" @click="open.mappings.push({ source: '', source_code: '', code: '' })">{{ t('Add mapping') }}</button></p>
      </section>
      <section v-if="unmapped.length" class="card">
        <h2>{{ t('Waiting for a mapping') }}</h2>
        <ul>
          <li v-for="u in unmapped" :key="`${u.source}/${u.source_code}`">
            {{
              u.records === 1
                ? t('{source} sends “{code}” in one record', { source: u.source, code: u.source_code })
                : t('{source} sends “{code}” in {n} records', { source: u.source, code: u.source_code, n: count(u.records) })
            }}
            <button type="button" class="link" @click="open.mappings.push({ source: u.source, source_code: u.source_code, code: '' })">{{ t('Map it') }}</button>
          </li>
        </ul>
      </section>
    </fieldset>
    <p class="actions">
      <button v-if="isSteward" :disabled="busy">{{ t('Save') }}</button>
      <button type="button" class="plain" @click="open = undefined">{{ t('Back to all lists') }}</button>
    </p>
  </form>
</template>
