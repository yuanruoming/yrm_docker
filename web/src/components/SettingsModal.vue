<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import { toast } from '../lib/toast'
import { openMenuForAnchor } from '../lib/menu'
import { lookupIcon, prettyName } from '../lib/homeApps'
import AppIcon from './AppIcon.vue'
import WallpaperEditor from './WallpaperEditor.vue'
import { frameOf, frameStyle, parseFrames, wallpaperName } from '../lib/wallpaper'
import WindowShell from './WindowShell.vue'
import BaseModal from './BaseModal.vue'
import Icon from './Icon.vue'
import AboutPage from './AboutPage.vue'
import BackupPage from './BackupPage.vue'
import NotificationsPage from './NotificationsPage.vue'

const props = defineProps({
  open: Boolean,
  apps: { type: Array, default: () => [] },
  settings: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['close', 'refresh', 'logged-out'])

const tab = ref('apps')
const NAV = [
  { key: 'apps', label: 'Apps', icon: 'apps' },
  { key: 'personalize', label: 'Personalize', icon: 'palette' },
  { key: 'account', label: 'Account', icon: 'user' },
  { key: 'notifications', label: 'Notifications', icon: 'bell' },
  { key: 'backup', label: 'Backup', icon: 'archive' },
]
const NAV_BOTTOM = [{ key: 'about', label: 'About', icon: 'info' }]
const heading = computed(() => [...NAV, ...NAV_BOTTOM].find((n) => n.key === tab.value)?.label || '')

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
  dockerContainer: '',
})

// Containers to link an app to (state dot on its icon). Loaded when the dialog opens.
const containerOptions = ref([])
async function loadContainerOptions() {
  try {
    const data = await apiFetch('/api/docker/containers')
    containerOptions.value = (data.containers || []).map((c) => ({ name: c.name, ports: c.ports || [], state: c.state, status: c.status, image: c.image, service: c.composeService, project: c.composeProject || '' }))
      .sort((a, b) => a.name.localeCompare(b.name))
  } catch {
    containerOptions.value = []
  }
}

// Guess the container from the URL's port (published host port) or the app name.
const suggestedContainer = computed(() => {
  if (!containerOptions.value.length) return ''
  let port = ''
  try {
    const u = new URL(appForm.url)
    port = u.port
  } catch { /* incomplete URL */ }
  if (port) {
    const hit = containerOptions.value.find((c) => c.ports.some((p) => p.startsWith(port + '→')))
    if (hit) return hit.name
  }
  const n = appForm.name.trim().toLowerCase()
  if (n.length >= 3) {
    const hit = containerOptions.value.find((c) => c.name.toLowerCase().includes(n))
    if (hit) return hit.name
  }
  return ''
})

// Container line: linked automatically; "Change" opens a popup menu (no layout change).
const containerAuto = ref(false) // linked by the guess, not by hand
const linkedOption = computed(() => containerOptions.value.find((c) => c.name === appForm.dockerContainer) || null)

function pickContainer(name) {
  appForm.dockerContainer = name
  containerAuto.value = false
}

// Picker: suggested first, then grouped by Compose project; searchable once the list is long.
function containerState(c) {
  if (c.state === 'running') return /unhealthy/i.test(c.status || '') ? 'problem' : 'running'
  return c.state === 'restarting' || c.state === 'dead' ? 'problem' : 'stopped'
}

function openContainerMenu(ev) {
  const cur = appForm.dockerContainer
  const suggested = suggestedContainer.value
  const item = (c) => {
    const pub = c.ports.map((p) => p.split('→')[0]).find((p) => /^\d+$/.test(p))
    return {
      label: c.name,
      icon: c.name === cur ? 'check' : undefined,
      status: containerState(c),
      meta: pub ? `:${pub}` : '',
      keywords: `${c.image} ${c.project} ${c.ports.join(' ')}`,
      action: () => pickContainer(c.name),
    }
  }
  const groups = new Map()
  for (const c of containerOptions.value) {
    if (c.name === suggested) continue
    const g = c.project || ''
    if (!groups.has(g)) groups.set(g, [])
    groups.get(g).push(c)
  }
  const names = [...groups.keys()].filter(Boolean).sort((a, b) => a.localeCompare(b))
  if (groups.has('')) names.push('')
  const items = []
  const sugg = containerOptions.value.find((c) => c.name === suggested)
  if (sugg) items.push({ heading: 'Suggested' }, item(sugg))
  for (const g of names) {
    items.push({ heading: g || 'Other' }, ...groups.get(g).map(item))
  }
  items.push({ sep: true }, { label: "None (don't link)", icon: cur ? undefined : 'check', always: true, action: () => pickContainer('') })
  openMenuForAnchor(ev.currentTarget, items, {
    search: containerOptions.value.length > 8,
    placeholder: 'Search containers…',
    empty: 'No matching containers',
  })
}

// Paste a URL → fill container, icon and name (only fields that are still empty).
let lastAutoUrl = ''
async function autoFill() {
  const url = appForm.url.trim()
  if (!/^https?:\/\/[^/]+/i.test(url) || url === lastAutoUrl) return
  lastAutoUrl = url
  if (containerOptions.value.length === 0) await loadContainerOptions()
  if (!appForm.dockerContainer && suggestedContainer.value) {
    appForm.dockerContainer = suggestedContainer.value
    containerAuto.value = true
  }
  const c = linkedOption.value
  // Name right away from the container; the page title only when there is none.
  if (!appForm.name && c) appForm.name = prettyName(c.service || c.name)
  if (!appForm.icon || !appForm.name) {
    fetchingIcon.value = true
    const found = await lookupIcon(url, appForm.name || '', c?.image || '', c?.name || '')
    fetchingIcon.value = false
    if (!appForm.icon && found.icon) appForm.icon = found.icon
    if (!appForm.name && found.title) appForm.name = found.title
  }
}

function onUrlPaste() {
  setTimeout(autoFill, 0) // after the pasted text lands in the field
}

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
  wallpaper_frames: '{}',
})

const playlist = ref([])
const editing = ref('') // wallpaper the editor opens on ('' = closed)

// Account
const accountUser = ref('')
// Which change dialog is open: '' | 'username' | 'password'
const accountDialog = ref('')
const emptyAccountForm = () => ({ currentPassword: '', newUsername: '', newPassword: '', confirm: '' })
const accountForm = reactive(emptyAccountForm())
const accountError = ref('')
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
  loadAccount()
}

function openAccountDialog(kind) {
  Object.assign(accountForm, emptyAccountForm())
  accountError.value = ''
  accountDialog.value = kind
}

async function saveAccount() {
  const kind = accountDialog.value
  accountError.value = ''
  const body = { currentPassword: accountForm.currentPassword, newUsername: '', newPassword: '' }
  if (kind === 'username') {
    const newUsername = accountForm.newUsername.trim()
    if (!newUsername || newUsername === accountUser.value) return (accountError.value = 'Enter a new username')
    if (/\s/.test(newUsername)) return (accountError.value = 'Username cannot contain spaces')
    body.newUsername = newUsername
  } else {
    if (accountForm.newPassword.length < 8) return (accountError.value = 'New password must be at least 8 characters')
    if (accountForm.newPassword !== accountForm.confirm) return (accountError.value = 'New passwords do not match')
    body.newPassword = accountForm.newPassword
  }
  if (!accountForm.currentPassword) return (accountError.value = 'Current password is required')
  accountBusy.value = true
  try {
    const data = await apiFetch('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify(body),
    })
    accountUser.value = data.username || accountUser.value
    accountDialog.value = ''
    Object.assign(accountForm, emptyAccountForm())
    toast.success(kind === 'username'
      ? 'Username updated. Other devices were signed out.'
      : 'Password updated. Other devices were signed out.')
  } catch (e) {
    accountError.value = e.message || 'Update failed'
  } finally {
    accountBusy.value = false
  }
}

watch(() => props.open, (val) => {
  if (val) {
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
      wallpaper_frames: props.settings.wallpaper_frames || '{}',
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
  toast.success(msg)
}

function fail(err) {
  toast.error(err?.message || String(err))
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
    dockerContainer: '',
  })
  lastAutoUrl = ''
  containerAuto.value = false
  showAppModal.value = true
  loadContainerOptions()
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
    dockerContainer: app.dockerContainer || '',
  })
  lastAutoUrl = app.url
  containerAuto.value = false
  showAppModal.value = true
  loadContainerOptions()
}

async function fetchFavicon() {
  if (!appForm.url) return
  fetchingIcon.value = true
  try {
    const c = linkedOption.value
    const data = await apiFetch('/api/icons/fetch', {
      method: 'POST',
      body: JSON.stringify({ url: appForm.url, name: appForm.name || c?.service || '', image: c?.image || '', container: appForm.dockerContainer }),
    })
    appForm.icon = data.icon
    if (!appForm.name && data.title) appForm.name = data.title
    notify(data.source === 'library' ? 'Icon found in the icon library' : 'Icon fetched')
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
    dockerContainer: appForm.dockerContainer.trim(),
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
    keepLegacyFrame()
    localSettings.wallpaper_url = data.url
    await saveSettings()
    await loadWallpapers()
    notify('Wallpaper applied')
  } catch (e) {
    fail(e)
  } finally {
    ev.target.value = ''
  }
}

// The position set before each wallpaper had its own belongs to the wallpaper that was
// selected then: give it that frame before another one is selected.
function keepLegacyFrame() {
  const url = localSettings.wallpaper_url
  const frames = parseFrames(localSettings.wallpaper_frames)
  if (url && !frames[wallpaperName(url)]) {
    frames[wallpaperName(url)] = frameOf(localSettings, url)
    localSettings.wallpaper_frames = JSON.stringify(frames)
  }
  localSettings.wallpaper_pos_x = '50'
  localSettings.wallpaper_pos_y = '50'
  localSettings.wallpaper_scale = '1'
}

async function selectWallpaper(url) {
  if (url === localSettings.wallpaper_url) return
  keepLegacyFrame()
  localSettings.wallpaper_url = url
  await saveSettings()
}

async function removeWallpaper(url) {
  if (!(await confirmDialog({ title: 'Delete wallpaper?', message: 'The image file is removed.', confirmText: 'Delete', danger: true }))) return
  const name = wallpaperName(url)
  try {
    await apiFetch(`/api/wallpapers/${encodeURIComponent(name)}`, { method: 'DELETE' })
    const frames = parseFrames(localSettings.wallpaper_frames)
    delete frames[name]
    localSettings.wallpaper_frames = JSON.stringify(frames)
    if (localSettings.wallpaper_url === url) localSettings.wallpaper_url = ''
    playlist.value = playlist.value.filter((u) => u !== url)
    localSettings.wallpaper_playlist = JSON.stringify(playlist.value)
    await saveSettings()
    await loadWallpapers()
  } catch (e) {
    fail(e)
  }
}

function thumbStyle(url) {
  return frameStyle(frameOf(localSettings, url))
}

async function saveFrames(changed) {
  keepLegacyFrame()
  const frames = { ...parseFrames(localSettings.wallpaper_frames), ...changed }
  localSettings.wallpaper_frames = JSON.stringify(frames)
  editing.value = ''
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

// Used by the desktop / app right-click menus in App.vue.
function openTab(name) {
  if (name === tab.value && name !== 'account') return
  if (name === 'account') openAccountTab()
  else tab.value = name
}

defineExpose({ openTab, openAddApp, openEditApp })
</script>

<template>
  <WindowShell
    :open="open"
    logo="settings"
    title="Settings"
    :nav="NAV"
    :nav-bottom="NAV_BOTTOM"
    :active="tab"
    :heading="heading"
    @select="openTab"
    @close="emit('close')"
  >
    <template #actions>
      <button v-if="tab === 'apps'" class="btn primary small" @click="openAddApp">
        <Icon name="plus" :size="13" /><span>Add App</span>
      </button>
      <template v-if="tab === 'personalize'">
        <template v-if="localSettings.wallpaper_url && localSettings.wallpaper_mode !== 'slideshow'">
          <button class="btn small" @click="selectWallpaper('')">Use Default</button>
        </template>
        <label class="btn primary small">
          <Icon name="plus" :size="13" /><span>Upload Wallpaper</span>
          <input type="file" accept="image/*" hidden @change="uploadWallpaper" />
        </label>
      </template>
    </template>

    <!-- APPS -->
    <div v-if="tab === 'apps'" class="page">
      <div class="card list">
        <div v-for="app in apps" :key="app.id" class="app-row">
          <AppIcon :icon="app.icon" :name="app.name" :size="36" />
          <div class="app-meta">
            <div class="app-title">{{ app.name }}</div>
            <div class="app-sub">{{ app.url }}</div>
          </div>
          <button class="btn small pin-btn" :class="{ on: app.pinned }" @click="togglePin(app)">
            <Icon :name="app.pinned ? 'pin' : 'unpin'" :size="13" /><span>{{ app.pinned ? 'Pinned' : 'Pin' }}</span>
          </button>
          <button class="btn small" @click="openEditApp(app)"><Icon name="edit" :size="13" /><span>Edit</span></button>
          <button class="btn small danger" @click="deleteApp(app)"><Icon name="trash" :size="13" /><span>Delete</span></button>
        </div>
        <div v-if="!apps.length" class="empty">No apps yet. Click <strong>Add App</strong> to create one.</div>
      </div>
    </div>

    <!-- PERSONALIZE -->
    <div v-if="tab === 'personalize'" class="page">
      <div class="wp-bar">
        <span class="section-label">Wallpapers</span>
        <div class="wp-bar-right">
          <label class="check">
            <input type="checkbox" :checked="localSettings.wallpaper_mode === 'slideshow'" @change="toggleSlideshow" />
            <span>Slideshow</span>
          </label>
          <select
            v-model="localSettings.wallpaper_interval"
            :disabled="localSettings.wallpaper_mode !== 'slideshow'"
            class="text-in interval-sel"
            @change="saveSettings"
          >
            <option value="5">Every 5s</option>
            <option value="10">Every 10s</option>
            <option value="30">Every 30s</option>
            <option value="60">Every 60s</option>
          </select>
        </div>
      </div>

      <div class="card wp-box">
        <div v-if="!wallpapers.length" class="empty">No wallpapers yet — the default background is used. Click <strong>Upload Wallpaper</strong> to add one.</div>
        <div v-else class="wp-grid">
          <div
            v-for="wp in wallpapers"
            :key="wp"
            class="wp-card"
            :class="{ selected: localSettings.wallpaper_mode !== 'slideshow' && localSettings.wallpaper_url === wp }"
            @click="selectWallpaper(wp)"
          >
            <img :src="wp" :style="thumbStyle(wp)" alt="" />
            <button
              v-if="localSettings.wallpaper_mode === 'slideshow'"
              class="wp-pick"
              :class="{ on: isInPlaylist(wp) }"
              title="Include in slideshow"
              @click.stop="togglePlaylistItem(wp)"
            ><Icon v-if="isInPlaylist(wp)" name="check" :size="12" /></button>
            <button class="wp-del" @click.stop="removeWallpaper(wp)"><Icon name="x" :size="12" /></button>
            <button class="wp-edit" @click.stop="editing = wp"><Icon name="edit" :size="12" /></button>
          </div>
        </div>
      </div>
    </div>

    <!-- ABOUT -->
    <AboutPage v-if="tab === 'about'" />

    <!-- BACKUP -->
    <BackupPage v-if="tab === 'backup'" @restored="emit('refresh')" />
    <NotificationsPage v-if="tab === 'notifications'" />

    <!-- ACCOUNT -->
    <div v-if="tab === 'account'" class="page account">
      <div class="acc-head">
        <div class="acc-avatar">{{ (accountUser || '?').charAt(0).toUpperCase() }}</div>
        <div class="acc-name">{{ accountUser || '…' }}</div>
        <div class="acc-role">Administrator</div>
      </div>
      <div class="card acc-list">
        <div class="acc-row">
          <span class="acc-key">Username</span>
          <span class="acc-val">{{ accountUser }}</span>
          <button class="btn small" @click="openAccountDialog('username')">Change</button>
        </div>
        <div class="acc-row">
          <span class="acc-key">Password</span>
          <span class="acc-val dots">••••••••</span>
          <button class="btn small" @click="openAccountDialog('password')">Change</button>
        </div>
      </div>
    </div>
  </WindowShell>

  <!-- Change username / password -->
  <BaseModal
    :open="!!accountDialog"
    :title="accountDialog === 'username' ? 'Change Username' : 'Change Password'"
    form
    @close="accountDialog = ''"
    @submit="saveAccount"
  >
    <label v-if="accountDialog === 'username'" class="field">
      <span>New username</span>
      <input v-model="accountForm.newUsername" class="text-in" type="text" :placeholder="accountUser" autocomplete="username" autocapitalize="off" spellcheck="false" />
    </label>
    <label class="field">
      <span>Current password</span>
      <input v-model="accountForm.currentPassword" class="text-in" type="password" autocomplete="current-password" />
    </label>
    <template v-if="accountDialog === 'password'">
      <label class="field">
        <span>New password <em>(at least 8 characters)</em></span>
        <input v-model="accountForm.newPassword" class="text-in" type="password" autocomplete="new-password" />
      </label>
      <label class="field">
        <span>Confirm new password</span>
        <input v-model="accountForm.confirm" class="text-in" type="password" autocomplete="new-password" />
      </label>
    </template>
    <p class="form-hint">Other devices will be signed out.</p>
    <p v-if="accountError" class="form-error">{{ accountError }}</p>
    <template #footer>
      <button type="button" class="btn" @click="accountDialog = ''">Cancel</button>
      <button type="submit" class="btn primary" :disabled="accountBusy">{{ accountBusy ? 'Saving…' : 'Save' }}</button>
    </template>
  </BaseModal>

  <!-- Add / Edit App -->
  <BaseModal :open="showAppModal" :title="editingAppId ? 'Edit App' : 'Add App'" :width="460" form @close="showAppModal = false" @submit="saveApp">
    <label class="field">
      <span>URL</span>
      <div class="row">
        <input v-model="appForm.url" class="text-in" placeholder="https://..." required @blur="autoFill" @paste="onUrlPaste" />
        <button type="button" class="btn" :disabled="fetchingIcon || !appForm.url" @click="fetchFavicon">
          {{ fetchingIcon ? 'Fetching…' : 'Fetch Icon' }}
        </button>
      </div>
    </label>
    <label class="field">
      <span>Name</span>
      <input v-model="appForm.name" class="text-in" placeholder="My App" required />
    </label>
    <div class="field">
      <span>Icon <em>(emoji or image URL)</em></span>
      <div class="row">
        <div class="icon-prev">
          <AppIcon :icon="appForm.icon" :name="appForm.name" :size="38" />
          <span v-if="fetchingIcon" class="icon-spin" title="Looking for an icon…"></span>
        </div>
        <input v-model="appForm.icon" class="text-in" placeholder="🌐" />
        <label class="btn">
          Upload
          <input type="file" accept="image/*" hidden @change="uploadAppIcon" />
        </label>
      </div>
    </div>
    <div class="field">
      <span>Container <em>(shows a dot on the icon when it is stopped)</em></span>
      <div class="ct-line">
        <template v-if="appForm.dockerContainer">
          <i class="ct-dot" :class="linkedOption ? (linkedOption.state === 'running' ? 'on' : 'off') : 'gone'"></i>
          <span class="ct-name">{{ appForm.dockerContainer }}</span>
          <em v-if="containerAuto" class="ct-auto">auto</em>
          <em v-else-if="!linkedOption" class="ct-auto">not found</em>
        </template>
        <span v-else class="ct-none">None</span>
        <button type="button" class="link-btn" @click="openContainerMenu">{{ appForm.dockerContainer ? 'Change' : 'Link…' }}</button>
      </div>
    </div>
    <div class="row checks">
      <label class="check"><input type="checkbox" v-model="appForm.pinned" /> Pin to Dock</label>
      <label class="check"><input type="checkbox" v-model="appForm.openNewTab" /> Open in new tab</label>
    </div>
    <template #footer>
      <button type="button" class="btn" @click="showAppModal = false">Cancel</button>
      <button type="submit" class="btn primary">{{ editingAppId ? 'Save' : 'Add App' }}</button>
    </template>
  </BaseModal>

  <WallpaperEditor
    :open="!!editing"
    :wallpapers="wallpapers"
    :start="editing"
    :settings="localSettings"
    @close="editing = ''"
    @save="saveFrames"
  />
</template>

<style scoped>
.link-btn { align-self: flex-start; border: none; background: none; padding: 2px 0; color: var(--c-accent-text, #93c5fd); font-size: 12px; cursor: pointer; }
.link-btn:hover { text-decoration: underline; }
.icon-prev { position: relative; flex: none; }
.icon-spin {
  position: absolute;
  inset: 0;
  border-radius: 26%;
  background: rgba(10, 14, 22, 0.55) center / 18px 18px no-repeat;
  display: flex;
  align-items: center;
  justify-content: center;
}
.icon-spin::after {
  content: '';
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 2px solid rgba(255, 255, 255, 0.3);
  border-top-color: #fff;
  animation: icon-spin 0.8s linear infinite;
}
@keyframes icon-spin { to { transform: rotate(360deg); } }
.ct-line { display: flex; align-items: center; gap: 8px; min-height: 34px; padding: 0 2px; font-size: var(--fs-md); }
.ct-dot { width: 8px; height: 8px; border-radius: 50%; background: #64748b; flex: none; }
.ct-dot.on { background: var(--c-success, #22c55e); }
.ct-dot.off { background: #ef4444; }
.ct-name { font-weight: 500; }
.ct-auto { font-style: normal; font-size: 11px; color: var(--c-text-3); padding: 1px 6px; border-radius: 6px; background: rgba(255, 255, 255, 0.06); }
.ct-none { color: var(--c-text-3); }
.ct-line .link-btn { margin-left: auto; align-self: center; }
.page { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
.section-label { font-size: var(--fs-sm); }
.section-label { font-weight: 500; color: var(--c-text-2); }
.row { display: flex; gap: 8px; align-items: center; }
.checks { gap: 22px; padding-top: 2px; }

/* Apps */
.list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px; display: flex; flex-direction: column; }
.app-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--r-md);
}
.app-row + .app-row { border-top: 1px solid var(--c-border); border-radius: 0; }
.app-row:hover { background: var(--c-hover); }
.app-meta { flex: 1; min-width: 0; }
.app-title { font-size: var(--fs-md); font-weight: 500; }
.app-sub { font-size: 12px; color: var(--c-text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pin-btn { width: 84px; }
.pin-btn.on { background: rgba(34, 197, 94, 0.16); border-color: rgba(34, 197, 94, 0.4); color: var(--c-success-text); }
.empty { margin: auto; padding: 40px 16px; font-size: var(--fs-md); color: var(--c-text-3); text-align: center; }

/* Personalize */
.wp-bar { display: flex; align-items: center; justify-content: space-between; flex-shrink: 0; min-height: 30px; }
.wp-bar-right { display: flex; align-items: center; gap: 12px; }
.interval-sel:disabled { opacity: 0.4; cursor: default; }
.interval-sel { width: auto; padding: 5px 8px; font-size: 12px; background: #161d2d; }
.wp-box { flex: 1; min-height: 0; overflow-y: auto; padding: 12px; display: flex; flex-direction: column; }
.wp-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(170px, 1fr)); gap: 12px; }
.wp-card {
  position: relative;
  aspect-ratio: 16/10;
  border-radius: var(--r-md);
  overflow: hidden;
  border: 2px solid transparent;
  cursor: pointer;
  background: var(--c-surface-2);
}
.wp-card.selected { border-color: var(--c-accent-border); }
.wp-card img { width: 100%; height: 100%; object-fit: cover; }
.wp-del, .wp-pick, .wp-edit {
  position: absolute;
  top: 6px;
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: rgba(0, 0, 0, 0.6);
  color: #fff;
  cursor: pointer;
}
.wp-del { right: 6px; border-radius: 50%; opacity: 0; transition: opacity 0.12s ease; }
.wp-edit { top: auto; bottom: 6px; right: 6px; border-radius: 50%; opacity: 0; transition: opacity 0.12s ease; }
.wp-card:hover .wp-del, .wp-card:hover .wp-edit { opacity: 1; }
.wp-del:hover, .wp-edit:hover { background: rgba(0, 0, 0, 0.8); }
.wp-pick { left: 6px; border-radius: 6px; border: 1.5px solid rgba(255, 255, 255, 0.7); }
.wp-pick.on { background: var(--c-accent); border-color: var(--c-accent-border); }

/* Account */
.account { align-items: center; justify-content: center; gap: 22px; overflow-y: auto; }
.acc-head { display: flex; flex-direction: column; align-items: center; gap: 4px; }
.acc-avatar {
  width: 72px;
  height: 72px;
  margin-bottom: 8px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 30px;
  font-weight: 600;
  background: linear-gradient(135deg, #3b82f6, #8b5cf6);
  box-shadow: 0 8px 24px rgba(59, 130, 246, 0.3);
}
.acc-name { font-size: var(--fs-xl); font-weight: 600; }
.acc-role { font-size: var(--fs-sm); color: var(--c-text-3); }
.acc-list { width: min(520px, 100%); }
.acc-row { display: flex; align-items: center; gap: 16px; padding: 14px 18px; }
.acc-row + .acc-row { border-top: 1px solid var(--c-border); }
.acc-key { width: 96px; flex: none; font-size: var(--fs-md); color: var(--c-text-2); }
.acc-val { flex: 1; min-width: 0; font-size: var(--fs-md); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acc-val.dots { letter-spacing: 2px; color: var(--c-text-2); }
</style>
