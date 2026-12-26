<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, isAdmin, isSteward, loadModels, me, message, models, signedOut } from './api'

const route = useRoute()
const router = useRouter()
const error = ref('')
const domain = ref('')

async function start() {
  try {
    me.value = await api<{ name: string; role: string }>('GET', '/me')
    if (me.value.role) await loadModels()
  } catch (e) {
    if (!signedOut.value) error.value = message(e)
  }
}
void start()

// Pages outside a domain keep the last one chosen.
watch(
  [() => route.params.domain, models, () => route.path],
  () => {
    if (typeof route.params.domain === 'string') domain.value = route.params.domain
    if (!domain.value) domain.value = models.value[0]?.name ?? ''
    if (route.path === '/' && domain.value) void router.replace(`/d/${domain.value}`)
  },
  { immediate: true },
)

const pages = computed(() => {
  const base = `/d/${domain.value}`
  return [
    { to: base, label: 'Records', show: true },
    { to: `${base}/reviews`, label: 'Duplicates', show: true },
    { to: `${base}/import`, label: 'Import', show: isSteward.value },
    { to: `${base}/quality`, label: 'Quality', show: true },
    { to: `${base}/model`, label: 'Model', show: isAdmin.value },
  ].filter((p) => p.show)
})

async function signOut() {
  try {
    const res = await fetch('/auth/logout', { method: 'POST' })
    if (!res.ok) throw new Error(`Sign-out failed (${res.status})`)
    location.assign('/')
  } catch (e) {
    error.value = message(e)
  }
}
</script>

<template>
  <header>
    <strong>open-mdm</strong>
    <template v-if="models.length && !signedOut">
      <nav aria-label="Domain">
        <select :value="domain" aria-label="Domain" @change="router.push(`/d/${($event.target as HTMLSelectElement).value}`)">
          <option v-for="m in models" :key="m.name" :value="m.name">{{ m.label }}</option>
        </select>
        <RouterLink v-for="p in pages" :key="p.to" :to="p.to">{{ p.label }}</RouterLink>
      </nav>
      <nav aria-label="System" class="end">
        <RouterLink to="/codes">Reference data</RouterLink>
        <RouterLink v-if="isSteward" to="/jobs">Jobs</RouterLink>
        <RouterLink v-if="isAdmin" to="/admin">Admin</RouterLink>
        <span class="quiet">{{ me?.name }}</span>
        <button class="plain small" @click="signOut">Sign out</button>
      </nav>
    </template>
  </header>
  <main>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <section v-if="signedOut" class="center">
      <h1>Sign in to continue</h1>
      <p><a class="button" href="/auth/login">Sign in</a></p>
    </section>
    <section v-else-if="me && !me.role" class="center">
      <h1>No access yet</h1>
      <p>You are signed in as {{ me.name }}. Ask an administrator to give you a role.</p>
      <button class="plain" @click="signOut">Sign out</button>
    </section>
    <RouterView v-else-if="models.length" :key="$route.path" />
  </main>
</template>
