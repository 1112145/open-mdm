<script setup lang="ts">
import { domainLabel, type Job } from './api'
import { count, t, time } from './i18n'
import { say } from './server'

defineProps<{ jobs: Job[] }>()
const kind = (j: Job) => (j.kind === 'load' ? t('Load') : t('Match again'))
</script>

<template>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>{{ t('Job') }}</th>
          <th>{{ t('Status') }}</th>
          <th class="number">{{ t('Records') }}</th>
          <th class="number">{{ t('Refused') }}</th>
          <th>{{ t('Started by') }}</th>
          <th>{{ t('Started') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="j in jobs" :key="j.id">
          <td>{{ kind(j) }}: {{ (j.kind === 'load' ? j.name : say(j.name)) || domainLabel(j.entity_type) }}</td>
          <td>
            {{ say(j.status) }}
            <progress v-if="j.status === 'running'" :max="Math.max(j.total - j.bad, 1)" :value="j.done" />
            <div v-if="j.error" class="error">{{ say(j.error) }}</div>
          </td>
          <td class="number">{{ t('{done} of {total}', { done: count(j.done), total: count(j.total - j.bad) }) }}</td>
          <td class="number">
            <a v-if="j.bad" :href="`/api/v1/jobs/${j.id}/bad-rows`" download>{{ t('{n}, download', { n: count(j.bad) }) }}</a>
            <template v-else>0</template>
          </td>
          <td>{{ say(j.actor) }}</td>
          <td class="nowrap">{{ time(j.created_at) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
