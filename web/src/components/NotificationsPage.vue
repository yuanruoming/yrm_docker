<script setup>
import { computed, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import { apiFetch } from '../lib/api'
import { toast } from '../lib/toast'

// Settings › Notifications: a Telegram bot that tells you when something goes wrong.
// It only reports; nothing on the host is changed. The switch pauses it without
// forgetting the token; the first save that completes the setup turns it on.

const EVENTS = [
  { key: 'crash', label: 'A container crashes', hint: 'Stops on its own with an error. Stopping, updating or removing it yourself does not count.' },
  { key: 'restart', label: 'A container keeps crashing', hint: 'Three crashes within 10 minutes, usually a restart loop.' },
  { key: 'unhealthy', label: 'A container turns unhealthy', hint: 'Its health check fails.' },
  { key: 'recovered', label: 'A problem is over', hint: 'The container runs (or is healthy) again after one of the messages above.' },
  { key: 'disk', label: 'The disk is almost full', hint: 'Over 90% used on the disk holding your projects or yrm_docker data.' },
  { key: 'updates', label: 'Image updates are available', hint: 'Checks once a day. Nothing is downloaded or updated for you.' },
]

const saved = ref(null) // config as stored on the server
const token = ref('')
const chatId = ref('')
const chatName = ref('')
const showToken = ref(false)
const busy = ref('') // '' | detect | test | save

const dirty = computed(() => saved.value && (token.value.trim() !== saved.value.token || chatId.value.trim() !== saved.value.chatId))
const configured = computed(() => !!(saved.value?.token && saved.value?.chatId))
const status = computed(() => {
  if (!configured.value) return 'Not set up'
  if (!saved.value.enabled) return 'Paused'
  return saved.value.chatName ? `On · sends to ${saved.value.chatName}` : 'On'
})

onMounted(async () => {
  try {
    const cfg = await apiFetch('/api/notifications')
    saved.value = cfg
    token.value = cfg.token || ''
    chatId.value = cfg.chatId || ''
    chatName.value = cfg.chatName || ''
  } catch (err) {
    toast.error(err.message || 'Could not load notification settings.')
  }
})

async function put(cfg) {
  saved.value = await apiFetch('/api/notifications', { method: 'PUT', body: JSON.stringify(cfg) })
}

async function detect() {
  busy.value = 'detect'
  try {
    const res = await apiFetch('/api/notifications/detect', { method: 'POST', body: JSON.stringify({ token: token.value }) })
    chatId.value = res.chatId
    chatName.value = res.name
  } catch (err) {
    toast.error(err.message)
  } finally {
    busy.value = ''
  }
}

async function sendTest() {
  busy.value = 'test'
  try {
    await apiFetch('/api/notifications/test', { method: 'POST', body: JSON.stringify({ token: token.value, chatId: chatId.value }) })
    toast.success('Test message sent. Check Telegram.')
  } catch (err) {
    toast.error(err.message)
  } finally {
    busy.value = ''
  }
}

async function save() {
  busy.value = 'save'
  try {
    const first = !configured.value
    const cfg = { ...saved.value, token: token.value.trim(), chatId: chatId.value.trim(), chatName: chatName.value }
    if (first) cfg.enabled = true
    await put(cfg)
    toast.success(first && configured.value ? 'Notifications are on.' : 'Saved.')
  } catch (err) {
    toast.error(err.message)
  } finally {
    busy.value = ''
  }
}

async function setEnabled(on) {
  try {
    await put({ ...saved.value, enabled: on })
  } catch (err) {
    toast.error(err.message)
  }
}

async function toggle(key) {
  const events = { ...saved.value.events, [key]: !saved.value.events[key] }
  try {
    await put({ ...saved.value, events })
  } catch (err) {
    toast.error(err.message)
  }
}
</script>

<template>
  <div class="page notify">
    <div class="card nt-rows">
      <div class="nt-row">
        <div class="nt-icon"><Icon name="send" :size="18" /></div>
        <div class="nt-text">
          <h4>Telegram</h4>
          <p>{{ status }}</p>
        </div>
        <div class="nt-btns">
          <button class="btn" :disabled="!token || !chatId || !!busy" @click="sendTest">
            <span v-if="busy === 'test'" class="nt-spin"></span><span>Send Test</span>
          </button>
          <button class="btn primary" :disabled="!dirty || !!busy" @click="save">Save</button>
          <label class="switch nt-switch">
            <input type="checkbox" :checked="configured && saved.enabled" :disabled="!configured" @change="setEnabled($event.target.checked)" />
            <span></span>
          </label>
        </div>
      </div>
      <div class="nt-form">
        <label class="nt-label">Bot token</label>
        <div class="nt-secret">
          <input v-model="token" class="text-in" :class="{ masked: !showToken }" placeholder="123456789:AA…" autocomplete="off" spellcheck="false" />
          <button type="button" class="eye-btn" tabindex="-1" @click="showToken = !showToken"><Icon :name="showToken ? 'eye-off' : 'eye'" :size="14" /></button>
        </div>
        <label class="nt-label">Chat</label>
        <div class="nt-chat">
          <input v-model="chatId" class="text-in" placeholder="Chat ID" autocomplete="off" spellcheck="false" @input="chatName = ''" />
          <button class="btn" :disabled="!token || !!busy" @click="detect">
            <span v-if="busy === 'detect'" class="nt-spin"></span><span>Detect</span>
          </button>
          <span class="nt-who">{{ chatName ? 'Sends to ' + chatName : '' }}</span>
        </div>
      </div>
    </div>

    <div v-if="saved" class="card nt-list">
      <div class="nt-sub">Notify me when</div>
      <label v-for="e in EVENTS" :key="e.key" class="nt-item">
        <input type="checkbox" :checked="saved.events[e.key]" @change="toggle(e.key)" />
        <span class="nt-name">{{ e.label }}</span>
        <span class="nt-meta">{{ e.hint }}</span>
      </label>
    </div>
  </div>
</template>

<style scoped>
.nt-rows { flex: none; }
.nt-row { display: flex; align-items: center; gap: 16px; padding: 16px 18px; }
.nt-icon {
  width: 36px;
  height: 36px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 10px;
  background: var(--c-accent-soft);
  color: var(--c-accent-text);
}
.nt-text { flex: 1; min-width: 0; }
.nt-text h4 { font-size: 14px; font-weight: 600; margin-bottom: 3px; }
.nt-text p { font-size: 12.5px; line-height: 1.5; color: var(--c-text-3); }
.nt-btns { flex: none; display: flex; align-items: center; gap: 8px; }
.nt-switch { margin-left: 8px; }
.nt-form {
  display: grid;
  grid-template-columns: 90px minmax(0, 1fr);
  align-items: center;
  gap: 10px 14px;
  padding: 14px 18px 16px 70px;
  border-top: 1px solid var(--c-border);
}
.nt-label { font-size: 12.5px; color: var(--c-text-2); }
.nt-secret { position: relative; max-width: 520px; }
.nt-secret .text-in { width: 100%; padding-right: 32px; }
.nt-chat { display: flex; align-items: center; gap: 8px; min-width: 0; }
.nt-chat .text-in { width: 200px; }
.nt-who { font-size: 12px; color: var(--c-text-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.nt-list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px 0; }
.nt-sub { padding: 12px 18px 4px; font-size: 11px; color: var(--c-text-3); }
.nt-item { display: flex; align-items: center; gap: 12px; padding: 10px 18px; font-size: 13px; cursor: pointer; min-width: 0; }
.nt-item:hover { background: var(--c-hover); }
.nt-item input { width: auto; accent-color: var(--c-accent); flex: none; }
.nt-name { flex: none; width: 220px; color: var(--c-text); }
.nt-meta { flex: 1; min-width: 0; color: var(--c-text-3); font-size: 12px; }
.nt-spin {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  border: 2px solid rgba(255, 255, 255, 0.25);
  border-top-color: #fff;
  animation: nt-spin 0.8s linear infinite;
}
@keyframes nt-spin { to { transform: rotate(360deg); } }
</style>
