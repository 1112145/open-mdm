<script setup lang="ts">
import { ref } from 'vue'
import { loadModels, message, models, needsToken, setToken } from './api'

const token = ref('')
const error = ref('')

async function start() {
  error.value = ''
  try {
    await loadModels()
  } catch (e) {
    if (!needsToken.value) error.value = message(e)
  }
}
function signIn() {
  setToken(token.value)
  void start()
}
void start()
</script>

<template>
  <header>
    <strong>open-mdm</strong>
    <nav v-for="m in models" :key="m.name">
      <RouterLink :to="`/${m.name}`">{{ m.label }} records</RouterLink>
      <RouterLink :to="`/${m.name}/reviews`">{{ m.label }} reviews</RouterLink>
    </nav>
  </header>
  <main>
    <form v-if="needsToken" @submit.prevent="signIn">
      <label>API token <input v-model="token" type="password" required /></label>
      <button>Continue</button>
    </form>
    <p v-else-if="error" class="error" role="alert">{{ error }}</p>
    <RouterView v-else-if="models.length" :key="$route.path" />
  </main>
</template>
