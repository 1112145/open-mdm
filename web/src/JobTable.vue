<script setup lang="ts">
import { count, time, type Job } from './api'

defineProps<{ jobs: Job[] }>()
const kinds: Record<string, string> = { load: 'Load', rematch: 'Match again' }
</script>

<template>
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>Job</th>
          <th>Status</th>
          <th class="number">Records</th>
          <th class="number">Refused</th>
          <th>Started by</th>
          <th>Started</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="j in jobs" :key="j.id">
          <td>{{ kinds[j.kind] ?? j.kind }}: {{ j.name || j.entity_type }}</td>
          <td>
            {{ j.status }}
            <progress v-if="j.status === 'running'" :max="Math.max(j.total - j.bad, 1)" :value="j.done" />
            <div v-if="j.error" class="error">{{ j.error }}</div>
          </td>
          <td class="number">{{ count(j.done) }} of {{ count(j.total - j.bad) }}</td>
          <td class="number">
            <a v-if="j.bad" :href="`/api/v1/jobs/${j.id}/bad-rows`" download>{{ count(j.bad) }}, download</a>
            <template v-else>0</template>
          </td>
          <td>{{ j.actor }}</td>
          <td class="nowrap">{{ time(j.created_at) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
