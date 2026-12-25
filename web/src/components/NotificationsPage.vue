<script setup>
import { computed, onMounted, ref } from 'vue'
import Icon from './Icon.vue'
import BaseModal from './BaseModal.vue'
import { apiFetch } from '../lib/api'
import { configured, loadNotifications, saved, status } from '../lib/notifications'
import { toast } from '../lib/toast'

// Settings › Notifications: a Telegram bot that tells you when something goes wrong.
// It only reports; nothing on the host is changed. The switch pauses it without
// forgetting the token; the first save that completes the setup turns it on.
// Token and chat are read-only here and only change in the dialog, so a stray
// keystroke cannot cut the notifications off.

const EVENTS = [
  { key: 'crash', label: 'A container crashes', hint: 'It stops on its own with an error' },
  { key: 'restart', label: 'A container keeps crashing', hint: '3 crashes within 10 minutes' },
  { key: 'unhealthy', label: 'A container turns unhealthy', hint: 'Its health check fails' },
  { key: 'recovered', label: 'A problem is over', hint: 'It runs again after one of the messages above' },
  { key: 'disk', label: 'The disk is almost full', hint: '90% or more' },
  { key: 'backup', label: 'A scheduled backup fails', hint: 'Also when the backup disk is missing' },
  { key: 'updates', label: 'Image updates are available', hint: 'Checked once a day, nothing is downloaded' },
]

const busy = ref('') // '' | detect | test | save

const tokenHint = computed(() => {
  const t = saved.value?.token || ''
  return t ? '••••••••' + t.slice(-4) : ''
})

onMounted(async () => {
  try {
    await loadNotifications()
  } catch (err) {
    toast.error(err.message || 'Could not load notification settings.')
  }
})

async function put(cfg) {
  saved.value = await apiFetch('/api/notifications', { method: 'PUT', body: JSON.stringify(cfg) })
}

// Errors of the Set Up / Change dialog are shown in the dialog, not as toasts.
function fail(err) {
  if (dialog.value) dialogError.value = err.message
  else toast.error(err.message)
}

async function test(token, chatId) {
  busy.value = 'test'
  dialogError.value = ''
  try {
    await apiFetch('/api/notifications/test', { method: 'POST', body: JSON.stringify({ token, chatId }) })
    toast.success('Test message sent. Check Telegram.')
  } catch (err) {
    fail(err)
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

async function toggleLogs() {
  try {
    await put({ ...saved.value, logs: !saved.value.logs })
  } catch (err) {
    toast.error(err.message)
  }
}

// ---- Set up / Change dialog ----
const dialog = ref(false)
const form = ref({ token: '', chatId: '', chatName: '' })
const showToken = ref(false)
const dialogError = ref('')

function openDialog() {
  form.value = { token: saved.value.token || '', chatId: saved.value.chatId || '', chatName: saved.value.chatName || '' }
  showToken.value = false
  dialogError.value = ''
  dialog.value = true
}

async function detect() {
  busy.value = 'detect'
  dialogError.value = ''
  try {
    const res = await apiFetch('/api/notifications/detect', { method: 'POST', body: JSON.stringify({ token: form.value.token }) })
    form.value.chatId = res.chatId
    form.value.chatName = res.name
  } catch (err) {
    fail(err)
  } finally {
    busy.value = ''
  }
}

async function save() {
  busy.value = 'save'
  dialogError.value = ''
  try {
    const first = !configured.value
    const cfg = { ...saved.value, token: form.value.token.trim(), chatId: form.value.chatId.trim(), chatName: form.value.chatName }
    if (first) cfg.enabled = true
    await put(cfg)
    dialog.value = false
    toast.success(first && configured.value ? 'Notifications are on.' : 'Saved.')
  } catch (err) {
    fail(err)
  } finally {
    busy.value = ''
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
          <button v-if="configured" class="btn" :class="{ busy: busy === 'test' && !dialog }" :disabled="!!busy" @click="test(saved.token, saved.chatId)">Send Test</button>
          <button class="btn" :class="{ primary: !configured }" :disabled="!saved" @click="openDialog">{{ configured ? 'Change' : 'Set Up' }}</button>
          <label class="switch nt-switch">
            <input type="checkbox" :checked="configured && saved.enabled" :disabled="!configured" @change="setEnabled($event.target.checked)" />
            <span></span>
          </label>
        </div>
      </div>
      <div v-if="configured" class="nt-info">
        <span class="nt-label">Bot token</span><span class="nt-val">{{ tokenHint }}</span>
        <span class="nt-label">Chat</span><span class="nt-val">{{ saved.chatName ? `${saved.chatName} · ${saved.chatId}` : saved.chatId }}</span>
      </div>
    </div>

    <div v-if="saved" class="card nt-list">
      <div class="nt-sub">Notify me when</div>
      <label v-for="e in EVENTS" :key="e.key" class="nt-item">
        <input type="checkbox" :checked="saved.events[e.key]" @change="toggle(e.key)" />
        <span class="nt-name">{{ e.label }}</span>
        <span class="nt-meta">{{ e.hint }}</span>
      </label>
      <div class="nt-sub nt-sub-2">When a container fails</div>
      <label class="nt-item">
        <input type="checkbox" :checked="saved.logs" @change="toggleLogs" />
        <span class="nt-name">Include the last log lines</span>
        <span class="nt-meta">Goes through Telegram; passwords are hidden only where recognized</span>
      </label>
    </div>

    <BaseModal :open="dialog" :title="configured ? 'Change Telegram' : 'Set Up Telegram'" :width="480" form :error="dialogError" @close="dialog = false" @submit="save">
      <label class="field">
        <span>Bot token</span>
        <div class="nt-secret">
          <input v-model="form.token" class="text-in" :class="{ masked: !showToken }" placeholder="123456789:AA…" autocomplete="off" spellcheck="false" required />
          <button type="button" class="eye-btn" tabindex="-1" @click="showToken = !showToken"><Icon :name="showToken ? 'eye-off' : 'eye'" :size="14" /></button>
        </div>
      </label>
      <label class="field">
        <span>Chat</span>
        <div class="nt-chat">
          <input v-model="form.chatId" class="text-in" placeholder="Chat ID" autocomplete="off" spellcheck="false" required @input="form.chatName = ''" />
          <button type="button" class="btn" :class="{ busy: busy === 'detect' }" :disabled="!form.token || !!busy" @click="detect">Detect</button>
        </div>
        <em v-if="form.chatName">Sends to {{ form.chatName }}</em>
      </label>
      <template #footer>
        <button type="button" class="btn" :class="{ busy: busy === 'test' }" :disabled="!form.token || !form.chatId || !!busy" @click="test(form.token, form.chatId)">Send Test</button>
        <span class="nt-gap"></span>
        <button type="button" class="btn" @click="dialog = false">Cancel</button>
        <button type="submit" class="btn primary" :class="{ busy: busy === 'save' }" :disabled="!!busy">Save</button>
      </template>
    </BaseModal>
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
.nt-info {
  display: grid;
  grid-template-columns: 90px minmax(0, 1fr);
  gap: 8px 14px;
  padding: 12px 18px 14px 70px;
  border-top: 1px solid var(--c-border);
  font-size: 12.5px;
}
.nt-label { color: var(--c-text-3); }
.nt-val { color: var(--c-text-2); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.nt-secret { position: relative; }
.nt-secret .text-in { width: 100%; padding-right: 32px; }
.nt-chat { display: flex; align-items: center; gap: 8px; }
.nt-chat .text-in { flex: 1; min-width: 0; }
.nt-gap { flex: 1; }
.nt-list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px 0; }
.nt-sub { padding: 12px 18px 4px; font-size: 11px; color: var(--c-text-3); }
.nt-sub-2 { margin-top: 8px; padding-top: 14px; border-top: 1px solid var(--c-border); }
.nt-item { display: flex; align-items: center; gap: 12px; padding: 10px 18px; font-size: 13px; cursor: pointer; min-width: 0; }
.nt-item:hover { background: var(--c-hover); }
.nt-item input { width: auto; accent-color: var(--c-accent); flex: none; }
.nt-name { flex: none; width: 220px; color: var(--c-text); }
.nt-meta { flex: 1; min-width: 0; color: var(--c-text-3); font-size: 12px; }

.phone .nt-row { flex-wrap: wrap; gap: 12px; padding: 16px; }
.phone .nt-text { order: 0; }
.phone .nt-btns { order: 1; flex: 1 0 100%; }
.phone .nt-btns .btn { flex: 1; }
.phone .nt-info { padding: 12px 16px 14px; font-size: 13.5px; }
.phone .nt-text h4 { font-size: 15.5px; }
.phone .nt-text p { font-size: 13px; }
.phone .nt-list { flex: none; }
.phone .nt-sub { padding: 12px 16px 4px; font-size: 13px; }
.phone .nt-item { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 1px 14px; min-height: 60px; padding: 10px 16px; align-content: center; }
.phone .nt-item + .nt-item { border-top: 1px solid var(--c-border); }
.phone .nt-name { width: auto; font-size: 15px; }
.phone .nt-meta { font-size: 13px; }
/* The check box as a switch, beside both lines */
.phone .nt-item input { grid-area: 1 / 2 / 3 / 3; align-self: center; appearance: none; width: 46px; height: 27px; padding: 3px; border-radius: 999px; background: rgba(148, 163, 184, 0.28); transition: background 0.15s; }
.phone .nt-item input::before { content: ''; display: block; width: 21px; height: 21px; border-radius: 50%; background: #fff; transition: transform 0.15s; }
.phone .nt-item input:checked { background: var(--c-accent); }
.phone .nt-item input:checked::before { transform: translateX(19px); }
</style>
