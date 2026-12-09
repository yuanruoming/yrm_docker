<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'

// Full-screen sign-in (or first-run setup) shown before the home page.
const props = defineProps({
  setupRequired: Boolean,
  setupTokenRequired: Boolean,
  title: { type: String, default: 'YRM Home' },
})
const emit = defineEmits(['authenticated'])

const mode = ref(props.setupRequired ? 'setup' : 'login')
watch(() => props.setupRequired, (v) => { mode.value = v ? 'setup' : 'login' })

const form = ref({ username: '', password: '', confirm: '', token: '', remember: true })
const error = ref('')
const busy = ref(false)
const userRef = ref(null)

// Clock, like a NAS / desktop lock screen.
const now = ref(new Date())
let clock = null
const timeText = computed(() => now.value.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }))
const dateText = computed(() => now.value.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' }))

onMounted(async () => {
  clock = setInterval(() => { now.value = new Date() }, 10000)
  await nextTick()
  userRef.value?.focus()
})
onUnmounted(() => clearInterval(clock))

async function login() {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    await apiFetch('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username: form.value.username.trim(), password: form.value.password, remember: form.value.remember }),
    })
    form.value.password = ''
    emit('authenticated')
  } catch (e) {
    if (e.status === 409) {
      mode.value = 'setup'
      return
    }
    error.value = e.message || 'Sign in failed'
    form.value.password = ''
  } finally {
    busy.value = false
  }
}

async function setup() {
  if (busy.value) return
  error.value = ''
  const f = form.value
  const name = f.username.trim()
  if (!name) return (error.value = 'Username is required')
  if (/\s/.test(name)) return (error.value = 'Username cannot contain spaces')
  if (f.password.length < 8) return (error.value = 'Password must be at least 8 characters')
  if (f.password !== f.confirm) return (error.value = 'Passwords do not match')
  busy.value = true
  try {
    await apiFetch('/api/auth/setup', {
      method: 'POST',
      body: JSON.stringify({ username: name, password: f.password, setupToken: f.token.trim() }),
    })
    emit('authenticated')
  } catch (e) {
    if (e.status === 403) {
      mode.value = 'login'
      error.value = 'Setup was already completed. Please sign in.'
      return
    }
    error.value = e.message || 'Setup failed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="ls">
    <div class="ls-clock">
      <div class="ls-time">{{ timeText }}</div>
      <div class="ls-date">{{ dateText }}</div>
    </div>

    <form v-if="mode === 'login'" class="ls-card" @submit.prevent="login">
      <h1 class="ls-title">{{ title }}</h1>
      <p class="ls-sub">Sign in to continue</p>
      <input ref="userRef" v-model="form.username" class="ls-in" type="text" placeholder="Username" autocomplete="username" autocapitalize="off" spellcheck="false" required />
      <input v-model="form.password" class="ls-in" type="password" placeholder="Password" autocomplete="current-password" required />
      <label class="ls-remember">
        <input v-model="form.remember" type="checkbox" />
        <span>Remember me</span>
      </label>
      <p v-if="error" class="ls-err">{{ error }}</p>
      <button type="submit" class="ls-btn" :disabled="busy">{{ busy ? 'Signing in…' : 'Sign In' }}</button>
    </form>

    <form v-else class="ls-card" @submit.prevent="setup">
      <h1 class="ls-title">Welcome</h1>
      <p class="ls-sub">Create the admin account for {{ title }}</p>
      <input ref="userRef" v-model="form.username" class="ls-in" type="text" placeholder="Username" autocomplete="username" autocapitalize="off" spellcheck="false" required />
      <input v-model="form.password" class="ls-in" type="password" placeholder="Password (min 8 characters)" autocomplete="new-password" required />
      <input v-model="form.confirm" class="ls-in" type="password" placeholder="Confirm password" autocomplete="new-password" required />
      <input v-if="setupTokenRequired" v-model="form.token" class="ls-in" type="text" placeholder="Setup token (from container logs)" autocomplete="off" spellcheck="false" required />
      <p v-if="error" class="ls-err">{{ error }}</p>
      <button type="submit" class="ls-btn" :disabled="busy">{{ busy ? 'Creating…' : 'Create Account' }}</button>
    </form>
  </div>
</template>

<style scoped>
.ls {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 40px;
  padding: 24px;
  background: rgba(5, 8, 16, 0.45);
  backdrop-filter: blur(22px) saturate(1.1);
  color: #f3f6fc;
}
.ls-clock { text-align: center; text-shadow: 0 2px 18px rgba(0, 0, 0, 0.35); }
.ls-time { font-size: 72px; font-weight: 300; letter-spacing: -1px; line-height: 1; }
.ls-date { font-size: 16px; margin-top: 10px; color: rgba(255, 255, 255, 0.8); }
.ls-card {
  width: min(340px, 92vw);
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 26px 24px 22px;
  border-radius: 22px;
  background: rgba(20, 25, 38, 0.72);
  border: 1px solid rgba(255, 255, 255, 0.14);
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.4);
}
.ls-title { font-size: 20px; font-weight: 600; text-align: center; }
.ls-sub { font-size: 12.5px; color: rgba(255, 255, 255, 0.6); text-align: center; margin: -6px 0 6px; }
.ls-in {
  width: 100%;
  padding: 11px 13px;
  border-radius: 11px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.07);
  color: #fff;
  font-size: 14px;
  outline: none;
}
.ls-in:focus { border-color: rgba(96, 165, 250, 0.7); background: rgba(255, 255, 255, 0.1); }
.ls-remember { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; color: rgba(255, 255, 255, 0.8); cursor: pointer; align-self: flex-start; }
.ls-remember input { accent-color: #3b82f6; }
.ls-err { color: #fca5a5; font-size: 12.5px; }
.ls-btn {
  margin-top: 4px;
  padding: 11px;
  border-radius: 11px;
  border: 1px solid #60a5fa;
  background: #3b82f6;
  color: #fff;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
}
.ls-btn:hover:not(:disabled) { background: #2563eb; }
.ls-btn:disabled { opacity: 0.6; cursor: default; }
@media (max-height: 560px) {
  .ls-clock { display: none; }
}
</style>
