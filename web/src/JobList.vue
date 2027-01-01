<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { api, message, type Items, type Job } from './api'
import { t } from './i18n'
import JobTable from './JobTable.vue'

const jobs = ref<Job[]>()
const error = ref('')
let timer = 0
let gone = false

async function load() {
  try {
    jobs.value = (await api<Items<Job>>('GET', '/jobs')).items
    error.value = ''
  } catch (e) {
    error.value = message(e)
  }
  const open = jobs.value?.some((j) => j.status === 'queued' || j.status === 'running')
  if (!gone) timer = window.setTimeout(load, open ? 1000 : 10000)
}
void load()
onUnmounted(() => {
  gone = true
  clearTimeout(timer)
})
</script>

<template>
  <h1>{{ t('Jobs') }}</h1>
  <p class="quiet">{{ t('Refused rows can be downloaded for 7 days, corrected, and loaded again.') }}</p>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <p v-if="jobs && !jobs.length">{{ t('No jobs yet.') }}</p>
  <JobTable v-else-if="jobs" class="card" :jobs="jobs" />
</template>
