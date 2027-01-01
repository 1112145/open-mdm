<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { GuidePage } from 'virtual:guide/en'
import { lang, t, type Language } from './i18n'
import { message } from './api'

const props = defineProps<{ language: Language; page?: string }>()
const route = useRoute()
const pages = ref<GuidePage[]>()
const error = ref('')
const at = computed(() => (props.page ? (pages.value?.findIndex((p) => p.name === props.page) ?? -1) : 0))
const current = computed(() => pages.value?.[at.value])
// The steps for assistants can be copied as they are, with the real address.
const html = computed(() => {
  const text = current.value?.html ?? ''
  if (current.value?.name !== 'assistants' || !location.protocol.startsWith('https')) return text
  const example = 'https://mdm.example.com'
  return text.replaceAll(example, location.origin).replaceAll(encodeURIComponent(example), encodeURIComponent(location.origin))
})
const path = (p: GuidePage) => `/docs/${props.language}/${p.name}`

function show() {
  const target = route.hash && document.getElementById(decodeURIComponent(route.hash.slice(1)))
  if (target) target.scrollIntoView()
  else window.scrollTo(0, 0)
}
async function load() {
  lang.value = props.language // also when someone follows a link in the other language
  try {
    pages.value = (await (props.language === 'vi' ? import('virtual:guide/vi') : import('virtual:guide/en'))).default
    await nextTick()
    show()
  } catch (e) {
    error.value = message(e)
  }
}
void load()
watch(() => route.hash, show, { flush: 'post' })
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>
  <div v-else-if="pages" class="guide">
    <nav :aria-label="t('Pages of the guide')">
      <ul>
        <li v-for="p in pages" :key="p.name">
          <RouterLink :to="path(p)" :class="{ here: p === current }" :aria-current="p === current ? 'page' : undefined">{{ p.title }}</RouterLink>
          <ul v-if="p === current">
            <li v-for="s in p.sections" :key="s.id"><RouterLink :to="{ path: path(p), hash: `#${s.id}` }">{{ s.title }}</RouterLink></li>
          </ul>
        </li>
      </ul>
    </nav>
    <div v-if="current">
      <!-- Our own Markdown from docs/, turned into HTML when the app is built. -->
      <article class="prose" v-html="html"></article>
      <p class="turn">
        <RouterLink v-if="pages[at - 1]" :to="path(pages[at - 1]!)">{{ t('Previous: {title}', { title: pages[at - 1]!.title }) }}</RouterLink>
        <RouterLink v-if="pages[at + 1]" class="next" :to="path(pages[at + 1]!)">{{ t('Next: {title}', { title: pages[at + 1]!.title }) }}</RouterLink>
      </p>
    </div>
    <p v-else>{{ t('This page of the guide does not exist.') }}</p>
  </div>
</template>
