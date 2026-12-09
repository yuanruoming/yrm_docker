<script setup>
import { reactive, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import AppIcon from './AppIcon.vue'
import FramingModal from './FramingModal.vue'

const props = defineProps({
  open: Boolean,
  apps: { type: Array, default: () => [] },
  settings: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['close', 'refresh', 'logged-out'])

const tab = ref('apps')
const statusMsg = ref('')
const errorMsg = ref('')

// App Add/Edit Modal
const showAppModal = ref(false)
const editingAppId = ref(null)
const fetchingIcon = ref(false)
const appForm = reactive({
  name: '',
  url: '',
  icon: '',
  pinned: true,
  openNewTab: true,
  sortOrder: 0,
})

// Personalize
const wallpapers = ref([])
const localSettings = reactive({
  wallpaper_url: '',
  wallpaper_pos_x: '50',
  wallpaper_pos_y: '50',
  wallpaper_scale: '1',
  wallpaper_blur: '0',
  wallpaper_dim: '0.2',
  wallpaper_mode: 'static',
  wallpaper_interval: '10',
  wallpaper_playlist: '[]',
})

const playlist = ref([])
const showFraming = ref(false)

// Account
const accountUser = ref('')
const emptyAccountForm = () => ({ currentPassword: '', usernameCurrent: '', newUsername: '', newPassword: '', confirm: '' })
const accountForm = reactive(emptyAccountForm())
const accountBusy = ref(false)

async function loadAccount() {
  try {
    const data = await apiFetch('/api/auth/account')
    accountUser.value = data.username || ''
  } catch (e) {
    if (e.status === 401) emit('logged-out')
  }
}

function openAccountTab() {
  tab.value = 'account'
  Object.assign(accountForm, emptyAccountForm())
  loadAccount()
}

async function saveAccount(kind) {
  statusMsg.value = ''
  errorMsg.value = ''
  const body = { currentPassword: '', newUsername: '', newPassword: '' }
  if (kind === 'username') {
    const newUsername = accountForm.newUsername.trim()
    if (!newUsername || newUsername === accountUser.value) {
      errorMsg.value = 'Enter a new username'
      return
    }
    if (/\s/.test(newUsername)) {
      errorMsg.value = 'Username cannot contain spaces'
      return
    }
    if (!accountForm.usernameCurrent) {
      errorMsg.value = 'Current password is required'
      return
    }
    body.newUsername = newUsername
    body.currentPassword = accountForm.usernameCurrent
  } else {
    if (!accountForm.currentPassword) {
      errorMsg.value = 'Current password is required'
      return
    }
    if (accountForm.newPassword.length < 8) {
      errorMsg.value = 'New password must be at least 8 characters'
      return
    }
    if (accountForm.newPassword !== accountForm.confirm) {
      errorMsg.value = 'New passwords do not match'
      return
    }
    body.newPassword = accountForm.newPassword
    body.currentPassword = accountForm.currentPassword
  }
  accountBusy.value = kind
  try {
    const data = await apiFetch('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify(body),
    })
    accountUser.value = data.username || accountUser.value
    Object.assign(accountForm, emptyAccountForm())
    statusMsg.value = kind === 'username'
      ? 'Username updated. Other devices were signed out.'
      : 'Password updated. Other devices were signed out.'
  } catch (e) {
    errorMsg.value = e.message || 'Update failed'
  } finally {
    accountBusy.value = false
  }
}

async function logout(all) {
  if (all && !(await confirmDialog({
    title: 'Log out all devices?',
    message: 'Every session, including this one, will be signed out.',
    confirmText: 'Log Out All',
    danger: true,
  }))) return
  try {
    await apiFetch(all ? '/api/auth/logout-all' : '/api/auth/logout', { method: 'POST' })
  } catch {
    // Ignore: the session may already be gone.
  }
  emit('logged-out')
}

watch(() => props.open, (val) => {
  if (val) {
    statusMsg.value = ''
    errorMsg.value = ''
    Object.assign(localSettings, {
      wallpaper_url: props.settings.wallpaper_url || '',
      wallpaper_pos_x: props.settings.wallpaper_pos_x || '50',
      wallpaper_pos_y: props.settings.wallpaper_pos_y || '50',
      wallpaper_scale: props.settings.wallpaper_scale || '1',
      wallpaper_blur: props.settings.wallpaper_blur || '0',
      wallpaper_dim: props.settings.wallpaper_dim || '0.2',
      wallpaper_mode: props.settings.wallpaper_mode || 'static',
      wallpaper_interval: props.settings.wallpaper_interval || '10',
      wallpaper_playlist: props.settings.wallpaper_playlist || '[]',
    })
    try {
      const parsed = JSON.parse(localSettings.wallpaper_playlist)
      playlist.value = Array.isArray(parsed) ? parsed : []
    } catch {
      playlist.value = []
    }
    loadWallpapers()
  }
})

function notify(msg) {
  errorMsg.value = ''
  statusMsg.value = msg
  setTimeout(() => {
    if (statusMsg.value === msg) statusMsg.value = ''
  }, 2000)
}

function fail(err) {
  statusMsg.value = ''
  errorMsg.value = err?.message || String(err)
}

function openAddApp() {
  editingAppId.value = null
  Object.assign(appForm, {
    name: '',
    url: '',
    icon: '',
    pinned: true,
    openNewTab: true,
    sortOrder: 0,
  })
  showAppModal.value = true
}

function openEditApp(app) {
  editingAppId.value = app.id
  Object.assign(appForm, {
    name: app.name,
    url: app.url,
    icon: app.icon || '',
    pinned: !!app.pinned,
    openNewTab: app.openNewTab !== false,
    sortOrder: app.sortOrder || 0,
  })
  showAppModal.value = true
}

async function fetchFavicon() {
  if (!appForm.url) return
  fetchingIcon.value = true
  errorMsg.value = ''
  try {
    const data = await apiFetch('/api/icons/fetch', {
      method: 'POST',
      body: JSON.stringify({ url: appForm.url }),
    })
    appForm.icon = data.icon
    notify('Icon fetched')
  } catch (e) {
    fail(e)
  } finally {
    fetchingIcon.value = false
  }
}

async function uploadAppIcon(ev) {
  const file = ev.target.files?.[0]
  if (!file) return
  const fd = new FormData()
  fd.append('file', file)
  try {
    const data = await apiFetch('/api/icons/upload', { method: 'POST', body: fd })
    appForm.icon = data.url
    notify('Icon uploaded')
  } catch (e) {
    fail(e)
  } finally {
    ev.target.value = ''
  }
}

async function saveApp() {
  const payload = {
    name: appForm.name.trim(),
    url: appForm.url.trim(),
    icon: appForm.icon.trim() || '🌐',
    pinned: appForm.pinned,
    openNewTab: appForm.openNewTab,
    sortOrder: Number(appForm.sortOrder) || 0,
  }
  try {
    if (editingAppId.value) {
      await apiFetch(`/api/apps/${editingAppId.value}`, { method: 'PUT', body: JSON.stringify(payload) })
      notify('Saved')
    } else {
      await apiFetch('/api/apps', { method: 'POST', body: JSON.stringify(payload) })
      notify('Added')
    }
    showAppModal.value = false
    emit('refresh')
  } catch (e) {
    fail(e)
  }
}

async function togglePin(app) {
  try {
    await apiFetch(`/api/apps/${app.id}/pin`, {
      method: 'POST',
      body: JSON.stringify({ pinned: !app.pinned }),
    })
    emit('refresh')
  } catch (e) {
    fail(e)
  }
}

async function deleteApp(app) {
  if (!(await confirmDialog({
    title: 'Delete app?',
    message: `"${app.name}" will be removed from your home page.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/apps/${app.id}`, { method: 'DELETE' })
    emit('refresh')
  } catch (e) {
    fail(e)
  }
}

async function loadWallpapers() {
  try {
    const data = await apiFetch('/api/wallpapers')
    wallpapers.value = data.wallpapers || []
  } catch {
    wallpapers.value = []
  }
}

async function uploadWallpaper(ev) {
  const file = ev.target.files?.[0]
  if (!file) return
  const fd = new FormData()
  fd.append('file', file)
  try {
    const data = await apiFetch('/api/wallpapers', { method: 'POST', body: fd })
    localSettings.wallpaper_url = data.url
    localSettings.wallpaper_pos_x = '50'
    localSettings.wallpaper_pos_y = '50'
    localSettings.wallpaper_scale = '1'
    await saveSettings()
    await loadWallpapers()
    notify('Wallpaper applied')
  } catch (e) {
    fail(e)
  } finally {
    ev.target.value = ''
  }
}

async function selectWallpaper(url) {
  localSettings.wallpaper_url = url
  await saveSettings()
}

async function removeWallpaper(url) {
  const name = url.split('/').pop()
  try {
    await apiFetch(`/api/wallpapers/${encodeURIComponent(name)}`, { method: 'DELETE' })
    if (localSettings.wallpaper_url === url) {
      localSettings.wallpaper_url = ''
      await saveSettings()
    }
    await loadWallpapers()
  } catch (e) {
    fail(e)
  }
}

async function saveFraming({ posX, posY, scale }) {
  localSettings.wallpaper_pos_x = posX
  localSettings.wallpaper_pos_y = posY
  localSettings.wallpaper_scale = scale
  showFraming.value = false
  await saveSettings()
  notify('Saved')
}

async function saveSettings() {
  try {
    await apiFetch('/api/settings', {
      method: 'PUT',
      body: JSON.stringify({ ...localSettings }),
    })
    emit('refresh')
  } catch (e) {
    fail(e)
  }
}

async function toggleSlideshow() {
  localSettings.wallpaper_mode = localSettings.wallpaper_mode === 'slideshow' ? 'static' : 'slideshow'
  await saveSettings()
}

function isInPlaylist(wp) {
  if (playlist.value.length === 0) return true
  return playlist.value.includes(wp)
}

async function togglePlaylistItem(wp) {
  let next = [...playlist.value]
  if (next.length === 0) {
    // Switching from "all" to excluding this one
    next = wallpapers.value.filter((item) => item !== wp)
  } else if (next.includes(wp)) {
    next = next.filter((item) => item !== wp)
  } else {
    next.push(wp)
    if (next.length === wallpapers.value.length) {
      next = [] // All selected = empty array sentinel
    }
  }
  playlist.value = next
  localSettings.wallpaper_playlist = JSON.stringify(next)
  await saveSettings()
}
</script>

<template>
  <div v-if="open" class="settings-backdrop" @click.self="emit('close')">
    <div class="settings-window">
      <header class="sw-head">
        <div class="sw-tabs">
          <button :class="{ active: tab === 'apps' }" @click="tab = 'apps'">Apps</button>
          <button :class="{ active: tab === 'personalize' }" @click="tab = 'personalize'">Personalize</button>
          <button :class="{ active: tab === 'account' }" @click="openAccountTab">Account</button>
        </div>
        <div class="sw-feedback">
          <span v-if="statusMsg" class="msg-ok">{{ statusMsg }}</span>
          <span v-if="errorMsg" class="msg-err">{{ errorMsg }}</span>
          <button class="close-x" @click="emit('close')">×</button>
        </div>
      </header>

      <div class="sw-body">
        <!-- APPS TAB -->
        <div v-if="tab === 'apps'" class="apps-page">
          <div class="apps-toolbar">
            <span class="section-count">All Apps ({{ apps.length }})</span>
            <button class="btn primary" @click="openAddApp">Add +</button>
          </div>

          <div class="apps-box">
            <div v-for="app in apps" :key="app.id" class="app-row">
              <AppIcon :icon="app.icon" :name="app.name" :size="38" />
              <div class="app-meta">
                <div class="app-title">{{ app.name }}</div>
                <div class="app-sub">{{ app.url }}</div>
              </div>
              <button class="btn small pin-btn" :class="{ active: app.pinned }" @click="togglePin(app)">
                {{ app.pinned ? 'Pinned' : 'Pin' }}
              </button>
              <button class="btn small act-btn" @click="openEditApp(app)">Edit</button>
              <button class="btn small danger del-btn" @click="deleteApp(app)"><svg class="ic" viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg><span>Delete</span></button>
            </div>
            <div v-if="!apps.length" class="empty-state">
              No apps yet. Click <strong>Add +</strong> to create one.
            </div>
          </div>
        </div>

        <!-- ACCOUNT TAB -->
        <div v-if="tab === 'account'" class="account-page">
          <div class="account-wrap">
            <section class="panel acc-card acc-profile">
              <div class="acc-avatar">{{ (accountUser || '?').charAt(0).toUpperCase() }}</div>
              <div class="acc-who">
                <div class="acc-label">Signed in as</div>
                <div class="acc-name">{{ accountUser || '…' }}</div>
              </div>
              <div class="acc-actions">
                <button type="button" class="btn small" @click="logout(false)">Log Out</button>
                <button type="button" class="btn small danger" @click="logout(true)">Log Out All Devices</button>
              </div>
            </section>

            <form class="panel acc-card" @submit.prevent="saveAccount('username')">
              <h3 class="acc-title">Change Username</h3>
              <label class="acc-field">
                <span>New username</span>
                <input v-model="accountForm.newUsername" class="text-in" type="text" :placeholder="accountUser || 'username'" autocomplete="username" autocapitalize="off" spellcheck="false" />
              </label>
              <label class="acc-field">
                <span>Current password</span>
                <input v-model="accountForm.usernameCurrent" class="text-in" type="password" autocomplete="current-password" />
              </label>
              <div class="row end">
                <button type="submit" class="btn primary" :disabled="accountBusy">{{ accountBusy === 'username' ? 'Saving…' : 'Save Username' }}</button>
              </div>
            </form>

            <form class="panel acc-card" @submit.prevent="saveAccount('password')">
              <h3 class="acc-title">Change Password</h3>
              <label class="acc-field">
                <span>Current password</span>
                <input v-model="accountForm.currentPassword" class="text-in" type="password" autocomplete="current-password" />
              </label>
              <label class="acc-field">
                <span>New password <em>(at least 8 characters)</em></span>
                <input v-model="accountForm.newPassword" class="text-in" type="password" autocomplete="new-password" />
              </label>
              <label class="acc-field">
                <span>Confirm new password</span>
                <input v-model="accountForm.confirm" class="text-in" type="password" autocomplete="new-password" />
              </label>
              <p class="acc-hint">Changing your password signs out all other devices.</p>
              <div class="row end">
                <button type="submit" class="btn primary" :disabled="accountBusy">{{ accountBusy === 'password' ? 'Saving…' : 'Save Password' }}</button>
              </div>
            </form>
          </div>
        </div>

        <!-- PERSONALIZE TAB -->
        <div v-if="tab === 'personalize'" class="pers-page">
          <div class="panel effects-card">
            <div class="sliders-row">
              <label class="slider-field">
                <span>Blur ({{ localSettings.wallpaper_blur }}px)</span>
                <input type="range" min="0" max="24" step="1" v-model="localSettings.wallpaper_blur" @change="saveSettings" />
              </label>
              <label class="slider-field">
                <span>Dim ({{ localSettings.wallpaper_dim }})</span>
                <input type="range" min="0" max="0.7" step="0.05" v-model="localSettings.wallpaper_dim" @change="saveSettings" />
              </label>
            </div>
          </div>

          <div class="wp-header">
            <div class="row">
              <span class="section-count">Wallpapers</span>
              <button
                class="btn small"
                :class="{ active: localSettings.wallpaper_mode === 'slideshow' }"
                @click="toggleSlideshow"
              >
                {{ localSettings.wallpaper_mode === 'slideshow' ? 'Slideshow: On' : 'Slideshow: Off' }}
              </button>
              <select
                v-if="localSettings.wallpaper_mode === 'slideshow'"
                v-model="localSettings.wallpaper_interval"
                class="interval-sel"
                @change="saveSettings"
              >
                <option value="5">5s</option>
                <option value="10">10s</option>
                <option value="30">30s</option>
                <option value="60">60s</option>
              </select>
            </div>
            <div class="row">
              <button v-if="localSettings.wallpaper_url" class="btn" @click="showFraming = true">Edit Position</button>
              <label class="btn primary upload-btn">
                Upload Wallpaper
                <input type="file" accept="image/*" hidden @change="uploadWallpaper" />
              </label>
            </div>
          </div>

          <div class="wp-box">
            <div class="wp-grid">
              <div
                class="wp-card gradient-card"
                :class="{ selected: localSettings.wallpaper_mode !== 'slideshow' && !localSettings.wallpaper_url }"
                @click="selectWallpaper('')"
              >
                <span>Default</span>
              </div>
              <div
                v-for="wp in wallpapers"
                :key="wp"
                class="wp-card"
                :class="{ selected: localSettings.wallpaper_mode !== 'slideshow' && localSettings.wallpaper_url === wp }"
                @click="selectWallpaper(wp)"
              >
                <img :src="wp" alt="" />
                <button
                  v-if="localSettings.wallpaper_mode === 'slideshow'"
                  class="wp-pick"
                  :class="{ on: isInPlaylist(wp) }"
                  title="Include in slideshow"
                  @click.stop="togglePlaylistItem(wp)"
                >{{ isInPlaylist(wp) ? '✓' : '' }}</button>
                <button class="wp-del" title="Delete" @click.stop="removeWallpaper(wp)">×</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Add / Edit App Sub-Modal -->
    <div v-if="showAppModal" class="sub-backdrop" @click.self="showAppModal = false">
      <form class="sub-modal" @submit.prevent="saveApp">
        <div class="sub-head">
          <h3>{{ editingAppId ? 'Edit App' : 'Add App' }}</h3>
          <button type="button" class="close-x" @click="showAppModal = false">×</button>
        </div>

        <div class="row">
          <input v-model="appForm.url" class="text-in" placeholder="URL (https://...)" required />
          <button type="button" class="btn" :disabled="fetchingIcon" @click="fetchFavicon">
            {{ fetchingIcon ? 'Fetching...' : 'Fetch Icon' }}
          </button>
        </div>

        <input v-model="appForm.name" class="text-in" placeholder="App Name" required />

        <div class="row">
          <AppIcon :icon="appForm.icon" :name="appForm.name" :size="38" />
          <input v-model="appForm.icon" class="text-in" placeholder="Emoji or Icon URL" />
          <label class="btn upload-btn">
            Upload
            <input type="file" accept="image/*" hidden @change="uploadAppIcon" />
          </label>
        </div>

        <div class="checks-row">
          <label class="check-item"><input type="checkbox" v-model="appForm.pinned" /> Pin to Dock</label>
          <label class="check-item"><input type="checkbox" v-model="appForm.openNewTab" /> Open in new tab</label>
        </div>

        <div class="row end">
          <button type="button" class="btn" @click="showAppModal = false">Cancel</button>
          <button type="submit" class="btn primary">{{ editingAppId ? 'Save' : 'Add App' }}</button>
        </div>
      </form>
    </div>

    <!-- Drag-to-Frame Wallpaper Modal -->
    <FramingModal
      :open="showFraming"
      :imageUrl="localSettings.wallpaper_url"
      :posX="localSettings.wallpaper_pos_x"
      :posY="localSettings.wallpaper_pos_y"
      :scale="localSettings.wallpaper_scale"
      @close="showFraming = false"
      @save="saveFraming"
    />
  </div>
</template>

<style scoped>
.settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}
.settings-window {
  width: min(860px, 94vw);
  height: min(600px, 86vh);
  background: rgba(20, 25, 38, 0.92);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 22px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  color: #f3f6fc;
}
.sw-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 20px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  flex-shrink: 0;
}
.sw-tabs { display: flex; gap: 8px; }
.sw-tabs button {
  padding: 7px 14px;
  border-radius: 10px;
  border: 1px solid transparent;
  background: transparent;
  color: rgba(255, 255, 255, 0.7);
  cursor: pointer;
  font-size: 13px;
}
.sw-tabs button.active {
  background: rgba(255, 255, 255, 0.14);
  border-color: rgba(255, 255, 255, 0.2);
  color: #fff;
}
.sw-feedback { display: flex; align-items: center; gap: 10px; }
.msg-ok { color: #86efac; font-size: 12px; }
.msg-err { color: #fca5a5; font-size: 12px; }
.close-x {
  background: none;
  border: none;
  color: #fff;
  font-size: 22px;
  cursor: pointer;
  line-height: 1;
}
.sw-body {
  flex: 1;
  min-height: 0;
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
}

/* Apps Tab */
.apps-page {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.apps-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.section-count {
  font-size: 13px;
  font-weight: 500;
  color: rgba(255, 255, 255, 0.85);
}
.apps-box {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 16px;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.app-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.06);
}
.app-meta { flex: 1; min-width: 0; }
.app-title { font-size: 14px; font-weight: 500; }
.app-sub { font-size: 12px; color: rgba(255, 255, 255, 0.55); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.empty-state {
  margin: auto;
  font-size: 13px;
  color: rgba(255, 255, 255, 0.55);
}

/* Personalize Tab */
.pers-page {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.panel {
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 16px;
  padding: 14px 16px;
  flex-shrink: 0;
}
.sliders-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}
.slider-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.82);
}
.slider-field input { width: 100%; accent-color: #3b82f6; }
.wp-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-shrink: 0;
}
.wp-box {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid rgba(255, 255, 255, 0.07);
  border-radius: 16px;
  padding: 12px;
}
.wp-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px;
}
.wp-card {
  position: relative;
  aspect-ratio: 16/10;
  border-radius: 12px;
  overflow: hidden;
  border: 2px solid transparent;
  cursor: pointer;
  background: rgba(255, 255, 255, 0.06);
}
.wp-card.selected { border-color: #60a5fa; }
.wp-card img { width: 100%; height: 100%; object-fit: cover; }
.gradient-card {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  background: radial-gradient(circle at 20% 20%, #1d2b4a, #0b101b 70%);
}
.wp-del {
  position: absolute;
  top: 6px;
  right: 6px;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: none;
  background: rgba(0, 0, 0, 0.65);
  color: #fff;
  cursor: pointer;
}
.wp-pick {
  position: absolute;
  top: 6px;
  left: 6px;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  border: 1.5px solid rgba(255, 255, 255, 0.7);
  background: rgba(0, 0, 0, 0.45);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
}
.wp-pick.on {
  background: #3b82f6;
  border-color: #60a5fa;
}
.interval-sel {
  padding: 4px 8px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: #161d2d;
  color: #fff;
  font-size: 12px;
}

/* Sub-Modal */
.sub-backdrop {
  position: fixed;
  inset: 0;
  z-index: 70;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.sub-modal {
  width: min(440px, 95vw);
  background: rgba(20, 25, 38, 0.96);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 18px;
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  color: #f3f6fc;
}
.sub-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.sub-head h3 { font-size: 15px; font-weight: 600; }

.row { display: flex; gap: 8px; align-items: center; }
.row.end { justify-content: flex-end; }
.checks-row { display: flex; align-items: center; gap: 20px; padding: 2px 0; }
.check-item { display: inline-flex; align-items: center; gap: 7px; font-size: 13px; cursor: pointer; }
.check-item input { width: auto; accent-color: #3b82f6; }
.text-in {
  width: 100%;
  padding: 9px 11px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 13px;
  outline: none;
}
.btn {
  padding: 8px 12px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.btn.primary { background: #3b82f6; border-color: #60a5fa; }
.btn.danger { background: rgba(239, 68, 68, 0.2); border-color: rgba(239, 68, 68, 0.45); color: #fecaca; }
.btn.small { padding: 5px 9px; }
.pin-btn { width: 64px; text-align: center; }
.act-btn { width: 48px; text-align: center; }
.del-btn { display: inline-flex; align-items: center; justify-content: center; gap: 5px; }
.del-btn .ic { flex: none; }
.btn.active { background: rgba(46, 204, 113, 0.25); border-color: rgba(46, 204, 113, 0.5); }
.upload-btn { display: inline-flex; align-items: center; }

/* Account Tab */
.account-page { flex: 1; min-height: 0; overflow-y: auto; display: flex; align-items: center; }
.account-wrap {
  width: 100%;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  align-items: stretch;
}
@media (max-width: 760px) {
  .account-page { align-items: flex-start; }
  .account-wrap { grid-template-columns: 1fr; }
}
.acc-card { display: flex; flex-direction: column; gap: 12px; padding: 18px; }
.acc-card .row.end { margin-top: auto; }
.acc-profile { align-items: center; justify-content: center; text-align: center; gap: 14px; }
.acc-avatar {
  width: 64px;
  height: 64px;
  flex: none;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 26px;
  font-weight: 600;
  background: linear-gradient(135deg, #3b82f6, #8b5cf6);
}
.acc-who { max-width: 100%; }
.acc-label { font-size: 11.5px; color: rgba(255, 255, 255, 0.55); }
.acc-name { font-size: 17px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acc-actions { display: flex; flex-direction: column; gap: 8px; width: 100%; margin-top: 6px; }
.acc-actions .btn { width: 100%; padding: 8px 10px; }
.acc-title { font-size: 14px; font-weight: 600; }
.acc-field { display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: rgba(255, 255, 255, 0.75); }
.acc-field em { font-style: normal; color: rgba(255, 255, 255, 0.45); }
.acc-hint { font-size: 11.5px; color: rgba(255, 255, 255, 0.5); }
</style>
