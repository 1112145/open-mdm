<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  api, loadModels, modelOf, models, useTask, words,
  type Attribute, type CodeList, type Effect, type Items, type ModelDefinition, type Rule,
} from './api'
import HelpLink from './HelpLink.vue'
import { count, headingLabel, labelOf, t, time, type Plain } from './i18n'
import { say } from './server'

const props = defineProps<{ domain: string }>()
const router = useRouter()
const { busy, error, run } = useTask()
const model = ref<ModelDefinition>()
const basedOn = ref(0)
const effect = ref<Effect>()
const checked = ref('') // the definition that the preview was made for
const notice = ref('')
const lists = ref<CodeList[]>([])
const history = ref<{ version: number; actor: string; created_at: string; model: ModelDefinition }[]>([])

const attribute = (): Attribute => ({ name: '', label: '', normalizer: 'text', survivorship: 'most_recent' })

function open(definition: ModelDefinition) {
  const m = JSON.parse(JSON.stringify(definition)) as ModelDefinition & { version?: number }
  delete m.version
  m.source_priority ??= []
  m.matching.blocking ??= []
  m.matching.rules ??= []
  m.links ??= []
  model.value = m
  effect.value = undefined
}
async function load() {
  lists.value = (await api<Items<CodeList>>('GET', '/code-lists')).items
  if (!props.domain) {
    open({
      name: '', label: '', attributes: [{ ...attribute(), name: 'name', label: 'Name', normalizer: 'name', required: true }], source_priority: [],
      matching: { blocking: ['name'], rules: [{ attribute: 'name', comparator: 'exact', weight: 1 }], auto_threshold: 0.95, auto_min_weight: 1, review_threshold: 0.8, review_min_weight: 0.5 },
    })
    return
  }
  const m = modelOf(props.domain)
  if (!m) throw new Error(t('This domain does not exist.'))
  basedOn.value = m.version
  open(m)
  history.value = (await api<Items<(typeof history.value)[number]>>('GET', `/domains/${props.domain}/model/history`)).items
}
void run(load)

const names = computed(() => model.value?.attributes.map((a) => a.name).filter(Boolean) ?? [])
const statistical = computed(() => model.value?.matching.method === 'statistical')
const definition = computed(() => JSON.stringify(model.value))

function rename(a: Attribute, to: string) {
  const g = model.value?.matching
  const swap = (n: string) => (n === a.name ? to : n)
  if (g && a.name) {
    g.blocking = (g.blocking ?? []).map(swap)
    for (const r of g.rules ?? []) r.attribute = swap(r.attribute)
    if (g.typo_blocking) g.typo_blocking = { name: swap(g.typo_blocking.name), with: g.typo_blocking.with.map(swap) }
  }
  a.name = to
}
function remove(a: Attribute) {
  const m = model.value
  if (!m) return
  m.attributes = m.attributes.filter((x) => x !== a)
  const g = m.matching
  g.blocking = (g.blocking ?? []).filter((n) => n !== a.name)
  g.rules = (g.rules ?? []).filter((r) => r.attribute !== a.name)
  if (g.typo_blocking) {
    g.typo_blocking.with = g.typo_blocking.with.filter((n) => n !== a.name)
    if (g.typo_blocking.name === a.name || !g.typo_blocking.with.length) delete g.typo_blocking
  }
}
const rule = (a: Attribute) => model.value?.matching.rules?.find((r) => r.attribute === a.name)
function compare(a: Attribute, comparator: string) {
  const g = model.value?.matching
  if (!g) return
  const rules: Rule[] = g.rules ?? []
  const old = rules.find((r) => r.attribute === a.name)
  if (!comparator) g.rules = rules.filter((r) => r !== old)
  else if (old) old.comparator = comparator
  else g.rules = [...rules, { attribute: a.name, comparator, weight: 0.2 }]
}
function block(a: Attribute, on: boolean) {
  const g = model.value?.matching
  if (g) g.blocking = [...(g.blocking ?? []).filter((n) => n !== a.name), ...(on ? [a.name] : [])]
}
const input = (e: Event) => (e.target as HTMLInputElement).value
const ticked = (e: Event) => (e.target as HTMLInputElement).checked

const preview = () =>
  run(async () => {
    const text = definition.value
    effect.value = await api<Effect>('POST', `/domains/${model.value?.name}/model/preview`, { model: model.value, based_on: basedOn.value })
    checked.value = text
  })
const save = () =>
  run(async () => {
    const name = model.value?.name ?? ''
    if (!props.domain && models.value.some((m) => m.name === name)) throw new Error(t('There is already a domain called "{name}".', { name }))
    await api('PUT', `/domains/${name}/model`, { model: model.value, based_on: basedOn.value })
    await loadModels()
    if (!props.domain) {
      await router.push(`/d/${name}`)
      return
    }
    await load()
    notice.value = t('Saved. All records are being matched again; follow it under Jobs.')
  })
const outcomes: Record<string, Plain> = { auto: 'merge', review: 'ask a person', none: 'keep apart' }
function move(m: string, n: number) {
  const [before = '', after = ''] = m.split(' > ').map((d) => (outcomes[d] ? t(outcomes[d]) : d))
  return t('{n} pairs: {before} before, now {after}', { n: count(n), before, after })
}
// Vietnamese is the only other language of the web app so far.
function translate(x: { labels?: Record<string, string> }, e: Event) {
  const { vi: _, ...others } = x.labels ?? {}
  const text = input(e).trim()
  x.labels = text ? { ...others, vi: text } : Object.keys(others).length ? others : undefined
}
</script>

<template>
  <h1>
    {{ domain ? t('{label} model', { label: model ? headingLabel(model) : domain }) : t('New domain') }}
    <HelpLink page="configuring" />
  </h1>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="notice" role="status">{{ notice }}</p>
  <form v-if="model" class="stack wide" @submit.prevent="preview">
    <section class="card">
      <div class="row">
        <label>{{ t('Label') }} <input v-model.trim="model.label" required /></label>
        <label>{{ t('Label in Vietnamese') }} <input :value="model.labels?.vi" :placeholder="t('same as the label')" @change="translate(model, $event)" /></label>
        <label>{{ t('Name in the API') }} <input v-model.trim="model.name" required pattern="[a-z][a-z0-9_]*" :disabled="!!domain" /></label>
        <label>{{ t('Country calling code') }} <input v-model.trim="model.country_code" inputmode="numeric" pattern="\d{0,3}" placeholder="84" /></label>
        <label>
          {{ t('Sources, most trusted first') }}
          <input :value="model.source_priority?.join(', ')" placeholder="crm, erp" @change="model.source_priority = words(input($event))" />
        </label>
      </div>
    </section>

    <section class="card">
      <h2>{{ t('Attributes') }}</h2>
      <fieldset v-for="(a, i) in model.attributes" :key="i">
        <legend>{{ a.label ? labelOf(a) : t('New attribute') }}</legend>
        <div class="row">
          <label>{{ t('Label') }} <input v-model.trim="a.label" required /></label>
          <label>{{ t('Label in Vietnamese') }} <input :value="a.labels?.vi" :placeholder="t('same as the label')" @change="translate(a, $event)" /></label>
          <label>{{ t('Name in the API') }} <input :value="a.name" required pattern="[a-z][a-z0-9_]*" @change="rename(a, input($event).trim())" /></label>
          <label>
            {{ t('Kind') }}
            <select v-model="a.normalizer">
              <option value="text">{{ t('Text') }}</option>
              <option value="name">{{ t('Name') }}</option>
              <option value="email">{{ t('Email') }}</option>
              <option value="phone">{{ t('Phone') }}</option>
              <option value="code">{{ t('Code') }}</option>
            </select>
          </label>
          <label>
            {{ t('When sources differ') }}
            <select v-model="a.survivorship">
              <option value="most_recent">{{ t('Use the newest') }}</option>
              <option value="source_priority">{{ t('Use the most trusted source') }}</option>
            </select>
          </label>
          <label>
            {{ t('Compare as') }}
            <select :value="rule(a)?.comparator ?? ''" @change="compare(a, input($event))">
              <option value="">{{ t('Not compared') }}</option>
              <option value="exact">{{ t('Exact') }}</option>
              <option value="typo">{{ t('One typo allowed') }}</option>
              <option value="jaro_winkler">{{ t('Similar text') }}</option>
            </select>
          </label>
          <label v-if="rule(a) && !statistical">
            {{ t('Weight') }}
            <input :value="rule(a)?.weight" type="number" min="0.001" step="0.001" required @input="rule(a)!.weight = Number(input($event))" />
          </label>
        </div>
        <div class="row checks">
          <label class="tick"><input type="checkbox" :checked="a.required" @change="a.required = ticked($event) || undefined" /> {{ t('Required') }}</label>
          <label class="tick"><input type="checkbox" :checked="model.matching.blocking?.includes(a.name)" @change="block(a, ticked($event))" /> {{ t('Find duplicates and look up by it') }}</label>
        </div>
        <details>
          <summary>{{ t('Checks') }}</summary>
          <div class="row">
            <label>
              {{ t('Format') }}
              <select :value="a.format ?? ''" @change="a.format = input($event) || undefined">
                <option value="">{{ t('Any') }}</option>
                <option value="email">{{ t('Email address') }}</option>
                <option value="phone">{{ t('Phone number') }}</option>
                <option value="date">{{ t('Date (2026-01-31)') }}</option>
              </select>
            </label>
            <label>{{ t('Longest length') }} <input :value="a.max_length" type="number" min="1" @change="a.max_length = Number(input($event)) || undefined" /></label>
            <label>{{ t('Pattern (regular expression)') }} <input :value="a.pattern" @change="a.pattern = input($event) || undefined" /></label>
            <label>
              {{ t('Allowed values, separated by commas') }}
              <input :value="a.allowed?.join(', ')" @change="a.allowed = words(input($event)).length ? words(input($event)) : undefined" />
            </label>
            <label>
              {{ t('Code list') }}
              <select :value="a.code_list ?? ''" @change="a.code_list = input($event) || undefined">
                <option value="">{{ t('None') }}</option>
                <option v-if="a.code_list && !lists.some((l) => l.name === a.code_list)" :value="a.code_list">{{ t('{name} (not created yet)', { name: a.code_list }) }}</option>
                <option v-for="l in lists" :key="l.name" :value="l.name">{{ l.label }}</option>
              </select>
            </label>
            <label>
              {{ t('Words to ignore when comparing') }}
              <input :value="a.ignore_words?.join(', ')" placeholder="co, ltd" @change="a.ignore_words = words(input($event)).length ? words(input($event)) : undefined" />
            </label>
          </div>
        </details>
        <button v-if="model.attributes.length > 1" type="button" class="link" @click="remove(a)">{{ t('Remove {label}', { label: a.label ? labelOf(a) : t('attribute') }) }}</button>
      </fieldset>
      <p><button type="button" class="plain" @click="model.attributes.push(attribute())">{{ t('Add attribute') }}</button></p>
    </section>

    <section class="card">
      <h2>{{ t('Merging') }}</h2>
      <p v-if="statistical && model.matching.statistical" class="quiet">
        {{ t('This domain uses the statistical method, trained on the Quality page. Probabilities needed:') }}
      </p>
      <div v-if="statistical && model.matching.statistical" class="row">
        <label>{{ t('Merge from') }} <input v-model.number="model.matching.statistical.auto" type="number" min="0.5" max="1" step="any" required /></label>
        <label>{{ t('Ask a person from') }} <input v-model.number="model.matching.statistical.review" type="number" min="0.01" max="1" step="any" required /></label>
        <label class="tick"><button type="button" class="plain" @click="model.matching.method = undefined">{{ t('Use weights instead') }}</button></label>
      </div>
      <div v-else class="row">
        <label>{{ t('Merge from score') }} <input v-model.number="model.matching.auto_threshold" type="number" min="0.01" max="1" step="0.001" required /></label>
        <label>{{ t('with this much weight present') }} <input v-model.number="model.matching.auto_min_weight" type="number" min="0" step="0.001" required /></label>
        <label>{{ t('Ask a person from score') }} <input v-model.number="model.matching.review_threshold" type="number" min="0.01" max="1" step="0.001" required /></label>
        <label>{{ t('with this much weight present') }} <input v-model.number="model.matching.review_min_weight" type="number" min="0" step="0.001" required /></label>
      </div>
      <label class="tick">
        <input
          type="checkbox"
          :checked="!!model.matching.typo_blocking"
          :disabled="names.length < 2"
          @change="model.matching.typo_blocking = ticked($event) ? { name: names[0]!, with: names.slice(1, 2) } : undefined"
        />
        {{ t('Also find duplicates whose keys contain a typo (slower loading)') }}
      </label>
      <div v-if="model.matching.typo_blocking" class="row">
        <label>
          {{ t('Same initials in') }}
          <select v-model="model.matching.typo_blocking.name"><option v-for="n in names" :key="n">{{ n }}</option></select>
        </label>
        <label>
          {{ t('and half of any of') }}
          <select v-model="model.matching.typo_blocking.with" multiple required><option v-for="n in names" :key="n">{{ n }}</option></select>
        </label>
      </div>
    </section>

    <section class="card">
      <h2>{{ t('Links to other domains') }}</h2>
      <div v-for="(l, i) in model.links" :key="i" class="row">
        <label>{{ t('Label') }} <input v-model.trim="l.label" required :placeholder="t('Contact of')" /></label>
        <label>{{ t('Label in Vietnamese') }} <input :value="l.labels?.vi" placeholder="Người liên hệ của" @change="translate(l, $event)" /></label>
        <label>{{ t('Name in the API') }} <input v-model.trim="l.name" required pattern="[a-z][a-z0-9_]*" placeholder="contact_of" /></label>
        <label>
          {{ t('Points to') }}
          <select v-model="l.to" required><option v-for="m in models" :key="m.name" :value="m.name">{{ labelOf(m) }}</option></select>
        </label>
        <button type="button" class="link" @click="model.links?.splice(i, 1)">{{ t('Remove') }}</button>
      </div>
      <p><button type="button" class="plain" @click="model.links?.push({ name: '', label: '', to: models[0]?.name ?? '' })">{{ t('Add link') }}</button></p>
    </section>

    <section class="card">
      <h2>{{ t('Save') }}</h2>
      <template v-if="effect && checked === definition">
        <p v-if="!effect.sampled">{{ t('There are no records yet, so nothing changes for stored data.') }}</p>
        <template v-else>
          <p>{{ t('Checked on {records} random records and the {pairs} pairs they form:', { records: count(effect.sampled), pairs: count(effect.pairs) }) }}</p>
          <ul>
            <li v-if="!Object.keys(effect.moves).length">{{ t('No pair would be decided differently.') }}</li>
            <li v-for="(n, m) in effect.moves" :key="m">{{ move(String(m), n) }}</li>
            <li v-if="effect.new_issues">{{ t('{n} values would no longer pass the checks.', { n: count(effect.new_issues) }) }}</li>
            <li v-if="effect.fixed_issues">{{ t('{n} values would pass the checks again.', { n: count(effect.fixed_issues) }) }}</li>
          </ul>
          <p class="quiet">{{ t('Saving matches every record again in the background. Records already merged stay together unless a person splits them.') }}</p>
        </template>
        <button type="button" :disabled="busy" @click="save">{{ t('Save as version {n}', { n: basedOn + 1 }) }}</button>
      </template>
      <p v-else><button :disabled="busy">{{ t('Preview the effect') }}</button></p>
    </section>
  </form>

  <section v-if="history.length" class="card">
    <h2>{{ t('Versions') }}</h2>
    <ol>
      <li v-for="h in history" :key="h.version" :value="h.version">
        {{ say(h.actor) }}, <span class="quiet">{{ time(h.created_at) }}</span>
        <button v-if="h.version !== basedOn" class="link" @click="open(h.model)">{{ t('Open this version') }}</button>
      </li>
    </ol>
  </section>
  <p v-if="domain"><RouterLink to="/new-domain">{{ t('Create another domain') }}</RouterLink></p>
</template>
