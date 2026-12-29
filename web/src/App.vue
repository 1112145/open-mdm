<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, isAdmin, isSteward, loadModels, me, message, models, signedOut } from './api'
import { choose, labelOf, lang, languages, t, type Language } from './i18n'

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
    { to: base, label: t('Records'), show: true },
    { to: `${base}/reviews`, label: t('Duplicates'), show: true },
    { to: `${base}/import`, label: t('Import'), show: isSteward.value },
    { to: `${base}/quality`, label: t('Quality'), show: true },
    { to: `${base}/model`, label: t('Model'), show: isAdmin.value },
  ].filter((p) => p.show)
})

const guide = computed(() => route.path.startsWith('/docs'))
const other = computed<Language>(() => (lang.value === 'vi' ? 'en' : 'vi'))
// The language of the guide is part of its address, so that links keep it.
async function speak(l: Language) {
  choose(l)
  if (guide.value) await router.replace({ path: `/docs/${l}/${String(route.params.page ?? '')}`, hash: route.hash })
}

async function signOut() {
  try {
    const res = await fetch('/auth/logout', { method: 'POST' })
    if (!res.ok) throw new Error(t('Sign-out failed ({status})', { status: res.status }))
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
      <nav :aria-label="t('Domain')">
        <select :value="domain" :aria-label="t('Domain')" @change="router.push(`/d/${($event.target as HTMLSelectElement).value}`)">
          <option v-for="m in models" :key="m.name" :value="m.name">{{ labelOf(m) }}</option>
        </select>
        <RouterLink v-for="p in pages" :key="p.to" :to="p.to">{{ p.label }}</RouterLink>
      </nav>
    </template>
    <nav :aria-label="t('System')" class="end">
      <template v-if="models.length && !signedOut">
        <RouterLink to="/codes">{{ t('Reference data') }}</RouterLink>
        <RouterLink v-if="isSteward" to="/jobs">{{ t('Jobs') }}</RouterLink>
        <RouterLink v-if="isAdmin" to="/admin">{{ t('Admin') }}</RouterLink>
      </template>
      <RouterLink :to="`/docs/${lang}`" :class="{ here: guide }">{{ t('Guide') }}</RouterLink>
      <button class="link" :lang="other" @click="speak(other)">{{ languages[other] }}</button>
      <template v-if="me && !signedOut">
        <span class="quiet">{{ me.name }}</span>
        <button class="plain small" @click="signOut">{{ t('Sign out') }}</button>
      </template>
      <a v-else-if="signedOut && guide" class="button small" href="/auth/login">{{ t('Sign in') }}</a>
    </nav>
  </header>
  <main>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <!-- The guide is open to everyone. -->
    <RouterView v-if="guide" :key="$route.path" />
    <section v-else-if="signedOut" class="center">
      <h1>{{ t('Sign in to continue') }}</h1>
      <p><a class="button" href="/auth/login">{{ t('Sign in') }}</a></p>
      <p><RouterLink :to="`/docs/${lang}`">{{ t('New here? Read what open-mdm does and how to use it.') }}</RouterLink></p>
    </section>
    <section v-else-if="me && !me.role" class="center">
      <h1>{{ t('No access yet') }}</h1>
      <p>{{ t('You are signed in as {name}. Ask an administrator to give you a role.', { name: me.name }) }}</p>
      <button class="plain" @click="signOut">{{ t('Sign out') }}</button>
    </section>
    <RouterView v-else-if="models.length" :key="$route.path" />
  </main>
</template>
