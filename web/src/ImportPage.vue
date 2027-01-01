<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, modelOf, useTask } from './api'
import HelpLink from './HelpLink.vue'
import { labelOf, t } from './i18n'

const props = defineProps<{ domain: string }>()
const router = useRouter()
const { busy, error, run } = useTask()
const model = computed(() => modelOf(props.domain))
const file = ref<File>()
const preview = ref<{ columns: string[]; rows: string[][] }>()
const source = ref('')
const idColumn = ref('')
const columns = ref<Record<string, string>>({})
const named = computed(() => preview.value?.columns.filter(Boolean) ?? [])
const mapped = computed(() => Object.fromEntries(Object.entries(columns.value).filter(([, c]) => c)))

const plain = (s: string) =>
  s
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replaceAll('đ', 'd')
    .replace(/[^a-z0-9]/g, '')

function choose(e: Event) {
  file.value = (e.target as HTMLInputElement).files?.[0]
  preview.value = undefined
  const chosen = file.value
  if (!chosen) return
  void run(async () => {
    const form = new FormData()
    // The first part is enough: only 20 rows are shown.
    const head = chosen.size > 256 * 1024 ? chosen.slice(0, 256 * 1024) : chosen
    form.append('file', head, chosen.name)
    preview.value = await api('POST', `/domains/${props.domain}/csv/preview`, form)
    const find = (...names: string[]) => named.value.find((c) => names.map(plain).includes(plain(c))) ?? ''
    idColumn.value = find('id', 'source_id', `${props.domain}_id`, 'code', 'mã')
    columns.value = Object.fromEntries((model.value?.attributes ?? []).map((a) => [a.name, find(a.name, a.label, ...Object.values(a.labels ?? {}))]))
  })
}
function start() {
  void run(async () => {
    const form = new FormData()
    form.append('settings', JSON.stringify({ source: source.value.trim(), id_column: idColumn.value, columns: mapped.value }))
    form.append('file', file.value as File)
    await api('POST', `/domains/${props.domain}/csv`, form)
    await router.push('/jobs')
  })
}
</script>

<template>
  <h1>
    {{ t('Import {label} records', { label: model ? labelOf(model).toLowerCase() : domain }) }}
    <HelpLink page="using" section="load-a-file" />
  </h1>
  <p class="quiet">{{ t('CSV with a header line, up to 200 MB. Commas, semicolons and tabs all work, as do the files Excel saves.') }}</p>
  <p class="card"><input type="file" accept=".csv,.tsv,.txt,text/csv" :aria-label="t('CSV file')" @change="choose" /></p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <form v-if="preview" class="stack" @submit.prevent="start">
    <section class="card">
      <h2>{{ t('Where the data comes from') }}</h2>
      <label>{{ t('Source system') }} <input v-model="source" required placeholder="crm" list="sources" /></label>
      <datalist id="sources"><option v-for="s in model?.source_priority" :key="s" :value="s" /></datalist>
      <label>
        {{ t("Column with the source's own id") }}
        <select v-model="idColumn" required>
          <option value="" disabled>{{ t('Choose a column') }}</option>
          <option v-for="c in named" :key="c">{{ c }}</option>
        </select>
      </label>
    </section>
    <section class="card">
      <h2>{{ t('Which column fills which attribute') }}</h2>
      <label v-for="a in model?.attributes" :key="a.name">
        {{ a.required ? t('{label} (required)', { label: labelOf(a) }) : labelOf(a) }}
        <select v-model="columns[a.name]" :required="a.required">
          <option value="">{{ t('Leave empty') }}</option>
          <option v-for="c in named" :key="c">{{ c }}</option>
        </select>
      </label>
    </section>
    <section class="card">
      <h2>{{ t('First rows') }}</h2>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th v-for="(c, i) in preview.columns" :key="i">{{ c }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(r, i) in preview.rows.slice(0, 5)" :key="i">
              <td v-for="(v, j) in r" :key="j">{{ v }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <p>
      <button :disabled="busy || !Object.keys(mapped).length">{{ busy ? t('Sending…') : t('Import') }}</button>
    </p>
  </form>
</template>
