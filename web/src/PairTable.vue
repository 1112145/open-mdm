<script setup lang="ts">
import { computed } from 'vue'
import { modelOf, type Pair } from './api'
import { decimal, labelOf, percent, t } from './i18n'
import { say } from './server'

const props = defineProps<{ domain: string; pair: Pair; explain?: boolean }>()
const model = computed(() => modelOf(props.domain))
const statistical = computed(() => model.value?.matching.method === 'statistical')
const part = (name: string) => props.pair.parts?.find((p) => p.attribute === name)
const effect = (x: number) =>
  !statistical.value
    ? t('{n} points', { n: Math.round(x * 100) })
    : x >= 0
      ? t('For, {n} bits', { n: decimal(x) })
      : t('Against, {n} bits', { n: decimal(-x) })
</script>

<template>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>{{ explain ? t('{percent} match', { percent: percent(pair.score, 0) }) : '' }}</th>
          <th>{{ pair.a.source }} / {{ pair.a.source_id }}</th>
          <th>{{ pair.b.source }} / {{ pair.b.source_id }}</th>
          <template v-if="explain">
            <th class="number">{{ t('Alike') }}</th>
            <th class="number">{{ t('Adds to score') }}</th>
          </template>
        </tr>
      </thead>
      <tbody>
        <tr v-for="a in model?.attributes" :key="a.name">
          <th>{{ labelOf(a) }}</th>
          <td v-for="r in [pair.a, pair.b]" :key="r.id">
            {{ r.attributes[a.name] }}
            <div v-if="r.issues[a.name]" class="error">{{ t('Not used: {reason}', { reason: say(r.issues[a.name] ?? '') }) }}</div>
          </td>
          <template v-if="explain">
            <template v-if="part(a.name)">
              <td class="number">{{ percent(part(a.name)?.similarity ?? 0, 0) }}</td>
              <td class="number">{{ effect(part(a.name)?.effect ?? 0) }}</td>
            </template>
            <td v-else class="quiet number" colspan="2">{{ t('not compared') }}</td>
          </template>
        </tr>
      </tbody>
    </table>
  </div>
</template>
