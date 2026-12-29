<script setup lang="ts">
import { lang, t } from './i18n'

// Sections go by the English heading, in every language.
defineProps<{ page: string; section?: string }>()
</script>

<template>
  <RouterLink class="help" :to="{ path: `/docs/${lang}/${page}`, hash: section && `#${section}` }">{{ t('How this works') }}</RouterLink>
</template>
