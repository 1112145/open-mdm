<script setup lang="ts">
import { computed } from 'vue'
import { modelOf, type Pair } from './api'

const props = defineProps<{ domain: string; pair: Pair; explain?: boolean }>()
const model = computed(() => modelOf(props.domain))
const statistical = computed(() => model.value?.matching.method === 'statistical')
const part = (name: string) => props.pair.parts?.find((p) => p.attribute === name)
const effect = (x: number) =>
  statistical.value ? `${x >= 0 ? 'For' : 'Against'}, ${Math.abs(x).toFixed(1)} bits` : `${Math.round(x * 100)} points`
</script>

<template>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>{{ explain ? `${Math.round(pair.score * 100)}% match` : '' }}</th>
          <th>{{ pair.a.source }} / {{ pair.a.source_id }}</th>
          <th>{{ pair.b.source }} / {{ pair.b.source_id }}</th>
          <template v-if="explain">
            <th class="number">Alike</th>
            <th class="number">Adds to score</th>
          </template>
        </tr>
      </thead>
      <tbody>
        <tr v-for="a in model?.attributes" :key="a.name">
          <th>{{ a.label }}</th>
          <td v-for="r in [pair.a, pair.b]" :key="r.id">
            {{ r.attributes[a.name] }}
            <div v-if="r.issues[a.name]" class="error">Not used: {{ r.issues[a.name] }}</div>
          </td>
          <template v-if="explain">
            <template v-if="part(a.name)">
              <td class="number">{{ Math.round((part(a.name)?.similarity ?? 0) * 100) }}%</td>
              <td class="number">{{ effect(part(a.name)?.effect ?? 0) }}</td>
            </template>
            <td v-else class="quiet number" colspan="2">not compared</td>
          </template>
        </tr>
      </tbody>
    </table>
  </div>
</template>
