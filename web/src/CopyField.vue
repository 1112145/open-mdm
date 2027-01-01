<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { t } from './i18n'

const props = defineProps<{ label: string; value: string }>()
const input = useTemplateRef('input')
const copied = ref('')
const done = computed(() => copied.value === props.value)

async function copy() {
  input.value?.select()
  try {
    await navigator.clipboard.writeText(props.value)
    copied.value = props.value
  } catch {
    // Browsers allow this only over HTTPS. The text is selected now, so Ctrl+C copies it.
  }
}
</script>

<template>
  <div class="copy">
    <label>{{ label }}<input ref="input" :value="value" readonly @focus="input?.select()" /></label>
    <button type="button" class="plain" @click="copy">{{ done ? t('Copied') : t('Copy') }}</button>
  </div>
</template>
