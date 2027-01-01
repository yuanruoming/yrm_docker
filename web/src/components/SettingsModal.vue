<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import { toast } from '../lib/toast'
import { accountUser, endAllSessions, endSession, loadAccount } from '../lib/account'
import { deleteApp } from '../lib/homeApps'
import { categories, groupApps } from '../lib/categories'
import { serverAddress } from '../lib/serverAddress'
import ActionMenu from './ActionMenu.vue'
import AppIcon from './AppIcon.vue'
import WallpaperEditor from './WallpaperEditor.vue'
import { WALLPAPER_TYPES, frameOf, frameStyle, parseFrames, settingsAfterUpload, uploadMessage, uploadWallpapers, wallpaperName } from '../lib/wallpaper'
import WindowShell from './WindowShell.vue'
import AccountDialog from './settings/AccountDialog.vue'
import AppDialog from './settings/AppDialog.vue'
import CategoryDialog from './settings/CategoryDialog.vue'
import ServerAddressDialog from './settings/ServerAddressDialog.vue'
import Icon from './Icon.vue'
import AboutPage from './AboutPage.vue'
import BackupsPage from './backup/BackupsPage.vue'
import { openNew, running, usable } from './backup/useBackups'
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

// Personalize
const wallpapers = ref([])
const localSettings = reactive({
  wallpaper_url: '',
  wallpaper_mode: 'static',
  wallpaper_interval: '10',
  wallpaper_playlist: '[]',
  wallpaper_frames: '{}',
})

const playlist = ref([])
const editing = ref('') // wallpaper the editor opens on ('' = closed)
const uploading = ref(false)

// Account
const accountDialog = ref('') // '' | 'username' | 'password'
async function openAccountTab() {
  tab.value = 'account'
  if (!(await loadAccount())) emit('logged-out')
}
async function signOut() {
  await endSession()
  emit('logged-out')
}
async function signOutAll() {
  if (await endAllSessions()) emit('logged-out')
}

const appDialog = ref(null)
const categoryDialog = ref(null)
const appGroups = computed(() => groupApps(props.apps, categories.value, { empty: true }))
const addressDialog = ref(false)

function takeSettings() {
  Object.assign(localSettings, {
    wallpaper_url: props.settings.wallpaper_url || '',
    wallpaper_mode: props.settings.wallpaper_mode || 'static',
    wallpaper_interval: props.settings.wallpaper_interval || '10',
    wallpaper_playlist: props.settings.wallpaper_playlist || '[]',
    wallpaper_frames: props.settings.wallpaper_frames || '{}',
  })
  readPlaylist()
}

function readPlaylist() {
  try {
    const parsed = JSON.parse(localSettings.wallpaper_playlist)
    playlist.value = Array.isArray(parsed) ? parsed : []
  } catch {
    playlist.value = []
  }
}

watch(() => props.open, (val) => {
  if (val) {
    takeSettings()
    loadWallpapers()
  }
}, { immediate: true })

function notify(msg) {
  toast.success(msg)
}

function fail(err) {
  toast.error(err?.message || String(err))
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

async function loadWallpapers() {
  try {
    const data = await apiFetch('/api/wallpapers')
    wallpapers.value = data.wallpapers || []
  } catch {
    wallpapers.value = []
  }
}

async function onWallpapersPicked(ev) {
  const files = [...ev.target.files]
  ev.target.value = ''
  if (!files.length) return
  uploading.value = true
  const text = (n) => (files.length === 1 ? 'Uploading wallpaper…' : `Uploading ${n} of ${files.length}…`)
  const id = toast.progress(text(1))
  const result = await uploadWallpapers(files, (file) => {
    const body = new FormData()
    body.append('file', file)
    return apiFetch('/api/wallpapers', { method: 'POST', body })
  }, (n) => toast.update(id, text(n)))

  let saved = true
  let changed = {}
  if (result.added.length) {
    changed = settingsAfterUpload(localSettings, playlist.value, result.added, files.length)
    Object.assign(localSettings, changed)
    readPlaylist()
    if (Object.keys(changed).length) saved = await saveSettings({ replace: id })
    else emit('refresh')
    await loadWallpapers()
  }
  if (saved) {
    const { kind, text: message } = uploadMessage(result, !!changed.wallpaper_url)
    toast[kind](message, { replace: id })
  }
  uploading.value = false
}

async function selectWallpaper(url) {
  if (url === localSettings.wallpaper_url) return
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
  const frames = { ...parseFrames(localSettings.wallpaper_frames), ...changed }
  localSettings.wallpaper_frames = JSON.stringify(frames)
  if (!(await saveSettings())) return
  editing.value = ''
  notify('Saved')
}

// Returns whether it worked; if not, the page goes back to what is really saved.
async function saveSettings(toastOptions) {
  try {
    await apiFetch('/api/settings', {
      method: 'PUT',
      body: JSON.stringify({ ...localSettings }),
    })
    emit('refresh')
    return true
  } catch (e) {
    takeSettings()
    toast.error(`Could not save the settings: ${e.message}`, toastOptions)
    return false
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

defineExpose({ openTab, openAddApp: () => appDialog.value.add(), openEditApp: (app) => appDialog.value.edit(app) })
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
      <button v-if="tab === 'apps'" class="btn primary small" @click="appDialog.add()">
        <Icon name="plus" :size="13" /><span>Add App</span>
      </button>
      <button v-if="tab === 'backup'" class="btn primary small" :disabled="!usable || running" @click="openNew"><Icon name="plus" :size="13" /><span>New Backup</span></button>
      <template v-if="tab === 'personalize'">
        <template v-if="localSettings.wallpaper_url && localSettings.wallpaper_mode !== 'slideshow'">
          <button class="btn small" @click="selectWallpaper('')">Use Default</button>
        </template>
        <label class="btn primary small" :class="{ busy: uploading }">
          <Icon name="plus" :size="13" /><span>Upload Wallpaper</span>
          <input type="file" :accept="WALLPAPER_TYPES" multiple hidden :disabled="uploading" @change="onWallpapersPicked" />
        </label>
      </template>
    </template>

    <!-- APPS -->
    <div v-if="tab === 'apps'" class="page">
      <div class="card list">
        <template v-for="g in appGroups" :key="g.id">
        <div v-if="g.name" class="cat-row">
          <span>{{ g.name }}</span>
          <em v-if="!g.apps.length">No apps</em>
          <ActionMenu v-if="g.category" :items="categoryDialog?.menu(g.category)" />
        </div>
        <div v-for="app in g.apps" :key="app.id" class="app-row">
          <AppIcon :icon="app.icon" :name="app.name" :size="36" />
          <div class="app-meta">
            <div class="app-title">{{ app.name }}</div>
            <div class="app-sub">{{ app.url }}</div>
          </div>
          <button class="btn small pin-btn" :class="{ on: app.pinned }" @click="togglePin(app)">
            <Icon :name="app.pinned ? 'pin' : 'unpin'" :size="13" /><span>{{ app.pinned ? 'Pinned' : 'Pin' }}</span>
          </button>
          <button class="btn small" @click="appDialog.edit(app)"><Icon name="edit" :size="13" /><span>Edit</span></button>
          <button class="btn small danger" @click="deleteApp(app)"><Icon name="trash" :size="13" /><span>Delete</span></button>
        </div>
        </template>
        <div v-if="!appGroups.length" class="empty">No apps yet. Click <strong>Add App</strong> to create one.</div>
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
            @change="saveSettings()"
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
              @click.stop="togglePlaylistItem(wp)"
            ><Icon v-if="isInPlaylist(wp)" name="check" :size="12" /></button>
            <button class="wp-del" @click.stop="removeWallpaper(wp)"><Icon name="x" :size="12" /></button>
            <button class="wp-edit" @click.stop="editing = wp"><Icon name="edit" :size="12" /></button>
          </div>
        </div>
      </div>
    </div>

    <!-- ABOUT -->
    <AboutPage v-if="tab === 'about'" @refresh="emit('refresh')" />

    <!-- BACKUP -->
    <BackupsPage v-if="tab === 'backup'" :active="open" />
    <NotificationsPage v-if="tab === 'notifications'" />

    <!-- ACCOUNT -->
    <div v-if="tab === 'account'" class="page account">
      <div class="acc-head">
        <div class="acc-avatar">{{ (accountUser || '?').charAt(0).toUpperCase() }}</div>
        <div class="acc-name">{{ accountUser || '…' }}</div>
        <div class="acc-role">Administrator</div>
        <div class="acc-out">
          <button class="btn small" @click="signOut"><Icon name="logout" :size="13" /><span>Sign Out</span></button>
          <button class="btn small" @click="signOutAll">Sign Out All Devices</button>
        </div>
      </div>
      <div class="card acc-list">
        <div class="acc-row">
          <span class="acc-key">Username</span>
          <span class="acc-val">{{ accountUser }}</span>
          <button class="btn small" @click="accountDialog = 'username'">Change</button>
        </div>
        <div class="acc-row">
          <span class="acc-key">Password</span>
          <span class="acc-val dots">••••••••</span>
          <button class="btn small" @click="accountDialog = 'password'">Change</button>
        </div>
        <div class="acc-row">
          <span class="acc-key">Server address</span>
          <span class="acc-val">{{ serverAddress || 'Not set' }}</span>
          <button class="btn small" @click="addressDialog = true">Change</button>
        </div>
      </div>
    </div>
  </WindowShell>

  <AccountDialog v-model="accountDialog" />
  <AppDialog ref="appDialog" />
  <CategoryDialog ref="categoryDialog" />
  <ServerAddressDialog v-model="addressDialog" />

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
.page { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
.section-label { font-size: var(--fs-sm); }
.section-label { font-weight: 500; color: var(--c-text-2); }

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
.cat-row { flex: none; display: flex; align-items: center; gap: 10px; min-height: 40px; padding: 4px 12px; font-size: var(--fs-sm); font-weight: 600; color: var(--c-text-2); }
.cat-row:not(:first-child) { margin-top: 10px; }
.cat-row em { font-style: normal; font-weight: 400; color: var(--c-text-3); }
.cat-row > :last-child:not(span, em) { margin-left: auto; }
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
.account { align-items: center; justify-content: safe center; gap: 22px; overflow-y: auto; }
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
.acc-out { display: flex; gap: 8px; margin-top: 10px; }
.acc-val { flex: 1; min-width: 0; font-size: var(--fs-md); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acc-val.dots { letter-spacing: 2px; color: var(--c-text-2); }
</style>
