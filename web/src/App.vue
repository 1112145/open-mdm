<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, isAdmin, isSteward, loadModels, me, message, models, signedOut } from './api'
import { choose, labelOf, lang, languages, t, type Language } from './i18n'
import Icon, { type IconName } from './Icon.vue'

const route = useRoute()
const router = useRouter()
const error = ref('')
const domain = ref('')

// Signing in leaves the app. The page that the person wanted waits here.
const wanted = 'wanted page'
const remember = () => sessionStorage.setItem(wanted, route.fullPath)
async function goBack() {
  const page = sessionStorage.getItem(wanted)
  sessionStorage.removeItem(wanted)
  await router.isReady()
  if (page && route.path === '/') await router.replace(page)
}

async function start() {
  try {
    me.value = await api<{ name: string; role: string }>('GET', '/me')
    await goBack()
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

interface Page {
  to: string
  label: string
  icon: IconName
  show: boolean
  here?: boolean
}
const pages = computed(() => {
  const base = `/d/${domain.value}`
  const all: Page[] = [
    { to: base, label: t('Records'), icon: 'records', show: true, here: route.path.startsWith('/golden/') },
    { to: `${base}/reviews`, label: t('Duplicates'), icon: 'duplicates', show: true },
    { to: `${base}/import`, label: t('Import'), icon: 'import', show: isSteward.value },
    { to: `${base}/quality`, label: t('Quality'), icon: 'quality', show: true },
    { to: `${base}/model`, label: t('Model'), icon: 'model', show: isAdmin.value },
  ]
  return all.filter((p) => p.show)
})
const system = computed(() => {
  const known = models.value.length > 0 && !signedOut.value
  const all: Page[] = [
    { to: '/codes', label: t('Reference data'), icon: 'codes', show: known },
    { to: '/jobs', label: t('Jobs'), icon: 'jobs', show: known && isSteward.value },
    { to: '/assistants', label: t('AI assistants'), icon: 'assistants', show: known },
    { to: '/admin', label: t('Admin'), icon: 'admin', show: known && isAdmin.value },
    { to: `/docs/${lang.value}`, label: t('Guide'), icon: 'guide', show: true, here: guide.value },
  ]
  return all.filter((p) => p.show)
})

const guide = computed(() => route.path.startsWith('/docs'))
// An assistant asks for permission there, so the page shows nothing else.
const allow = computed(() => route.path === '/allow')
// The language of the guide is part of its address, so that links keep it.
async function speak(l: Language) {
  choose(l)
  if (guide.value) await router.replace({ path: `/docs/${l}/${String(route.params.page ?? '')}`, hash: route.hash })
}

// Only narrow screens hide the navigation.
const open = ref(false)
watch(() => route.path, () => (open.value = false))

const letters = (name: string) => {
  const words = name.split(/[\s@._-]+/).filter(Boolean)
  return ((words[0]?.[0] ?? '') + (words.length > 1 ? (words.at(-1)?.[0] ?? '') : '')).toUpperCase()
}
const roleName = computed(() => ({ viewer: t('Viewer'), steward: t('Steward'), admin: t('Administrator') })[me.value?.role ?? ''])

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
  <div v-if="guide || (me?.role && !signedOut && !allow)" class="shell">
    <header class="side" :class="{ open }">
      <RouterLink to="/" class="brand"><img src="/icon.svg" alt="" />Open MDM</RouterLink>
      <button class="menu" :aria-label="t('Menu')" :aria-expanded="open" @click="open = !open"><Icon :name="open ? 'close' : 'menu'" /></button>
      <nav v-if="models.length && !signedOut" :aria-label="t('Domain')">
        <select :value="domain" :aria-label="t('Domain')" @change="router.push(`/d/${($event.target as HTMLSelectElement).value}`)">
          <option v-for="m in models" :key="m.name" :value="m.name">{{ labelOf(m) }}</option>
        </select>
        <RouterLink v-for="p in pages" :key="p.to" :to="p.to" :class="{ here: p.here }"><Icon :name="p.icon" />{{ p.label }}</RouterLink>
      </nav>
      <nav :aria-label="t('System')">
        <RouterLink v-for="p in system" :key="p.to" :to="p.to" :class="{ here: p.here }"><Icon :name="p.icon" />{{ p.label }}</RouterLink>
      </nav>
      <div class="person">
        <template v-if="me && !signedOut">
          <div class="who">
            <span class="avatar" aria-hidden="true">{{ letters(me.name) }}</span>
            <span><b>{{ me.name }}</b><small>{{ roleName }}</small></span>
          </div>
          <button @click="signOut"><Icon name="leave" />{{ t('Sign out') }}</button>
        </template>
        <a v-else-if="signedOut" href="/auth/login" @click="remember"><Icon name="leave" />{{ t('Sign in') }}</a>
        <div class="languages">
          <button v-for="(name, l) in languages" :key="l" :lang="l" :aria-pressed="lang === l" @click="speak(l)">{{ name }}</button>
        </div>
      </div>
    </header>
    <main>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <!-- The guide is open to everyone. -->
      <RouterView v-if="guide || models.length" :key="$route.path" />
    </main>
  </div>

  <main v-else-if="signedOut || me || error" class="door" :class="{ wide: allow && !signedOut }">
    <p class="brand"><img src="/icon.svg" alt="" />Open MDM</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <template v-if="signedOut">
      <h1>{{ t('Sign in to continue') }}</h1>
      <p v-if="allow">{{ t('An AI assistant wants to connect to your account. You decide after you have signed in.') }}</p>
      <a class="button" href="/auth/login" @click="remember">{{ t('Sign in') }}</a>
      <a class="button plain" href="/auth/login?prompt=login" @click="remember">{{ t('Sign in with another account') }}</a>
      <p><RouterLink :to="`/docs/${lang}`">{{ t('New here? Read what open-mdm does and how to use it.') }}</RouterLink></p>
    </template>
    <RouterView v-else-if="me?.role" :key="route.fullPath" />
    <template v-else-if="me">
      <h1>{{ t('No access yet') }}</h1>
      <p>{{ t('You are signed in as {name}. Ask an administrator to give you a role.', { name: me.name }) }}</p>
      <button class="plain" @click="signOut">{{ t('Sign out') }}</button>
    </template>
    <div class="languages">
      <button v-for="(name, l) in languages" :key="l" :lang="l" :aria-pressed="lang === l" @click="speak(l)">{{ name }}</button>
    </div>
  </main>
</template>
