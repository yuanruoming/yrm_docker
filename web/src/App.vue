<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { apiFetch, setCsrfToken, setUnauthorizedHandler } from './lib/api'
import AppIcon from './components/AppIcon.vue'
import LaunchpadOverlay from './components/LaunchpadOverlay.vue'
import SettingsModal from './components/SettingsModal.vue'
import DockerModal from './components/DockerModal.vue'
import FilesModal from './components/FilesModal.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ToastHost from './components/ToastHost.vue'
import TransferPanel from './components/files/TransferPanel.vue'
import MusicCard from './components/files/MusicCard.vue'
import MenuHost from './components/MenuHost.vue'
import PhoneBar from './components/PhoneBar.vue'
import PhoneHome from './components/PhoneHome.vue'
import LoginScreen from './components/LoginScreen.vue'
import SystemTile from './components/SystemTile.vue'
import { resumeJobs } from './components/files/jobs'
import { toast } from './lib/toast'
import { takeUpdateResult } from './lib/about'
import { confirmDialog } from './lib/confirm'
import { appsChanged } from './lib/homeApps'
import { openContextMenu } from './lib/menu'
import { useEscape } from './lib/escape'
import { isPhone } from './lib/phone'
import { frameOf, frameStyle } from './lib/wallpaper'

const authenticated = ref(false)
watch(authenticated, (on) => { if (on) resumeJobs() })
const settings = ref({})
const apps = ref([])
const wallpapers = ref([])
const slideIndex = ref(0)
let slideTimer = null

const showLaunchpad = ref(false)
const showSettings = ref(false)
const showDocker = ref(false)
const showFiles = ref(false)
const windowOpen = computed(() => showSettings.value || showDocker.value || showFiles.value)
const settingsRef = ref(null)
const dockerRef = ref(null)
const phoneTab = computed(() => (showDocker.value ? 'docker' : showFiles.value ? 'files' : showSettings.value ? 'settings' : 'home'))
const desktopRef = ref(null)

// Until the first bootstrap returns we show nothing, to avoid flashing the login page.
const ready = ref(false)
const setupRequired = ref(false)
const setupTokenRequired = ref(false)

const pinnedApps = computed(() => apps.value.filter((a) => a.pinned))

// Each wallpaper has its own position, zoom and dim (Settings › Personalize › ✎).
const activeFrame = computed(() => frameOf(settings.value, activeWallpaper.value))
const wallpaperStyle = computed(() => frameStyle(activeFrame.value))
const dimOpacity = computed(() => activeFrame.value.dim)

const activeWallpaper = computed(() => {
  if (settings.value.wallpaper_mode === 'slideshow') {
    let list = []
    try {
      const parsed = JSON.parse(settings.value.wallpaper_playlist || '[]')
      if (Array.isArray(parsed) && parsed.length > 0) {
        list = parsed.filter((u) => wallpapers.value.includes(u))
      }
    } catch {
      list = []
    }
    if (list.length === 0) list = wallpapers.value
    if (list.length > 0) {
      return list[slideIndex.value % list.length]
    }
  }
  return settings.value.wallpaper_url || ''
})

function resetSlideTimer() {
  if (slideTimer) {
    clearInterval(slideTimer)
    slideTimer = null
  }
  if (settings.value.wallpaper_mode !== 'slideshow') return
  const sec = Math.max(3, Number(settings.value.wallpaper_interval || 10))
  slideTimer = setInterval(() => {
    slideIndex.value += 1
  }, sec * 1000)
}


async function loadBootstrap() {
  let data
  try {
    data = await apiFetch('/api/bootstrap')
  } catch (e) {
    toast.error(e.message || 'Failed to load')
    return
  } finally {
    ready.value = true
  }
  authenticated.value = !!data.authenticated
  setupRequired.value = !!data.setupRequired
  setupTokenRequired.value = !!data.setupTokenRequired
  setCsrfToken(data.csrfToken || '')
  settings.value = data.settings || {}
  apps.value = data.apps || []
  wallpapers.value = data.wallpapers || []
  resetSlideTimer()
  // Back from a self-update reload: say what changed.
  if (authenticated.value) {
    const msg = takeUpdateResult()
    if (msg) toast.success(msg)
  }
}

// ---- Linked container status (dot on Dock / Launchpad icons) ----
const appStatus = ref({}) // { [appId]: { state, containerId, container, status } }
let statusTimer = 0

async function loadAppStatus() {
  if (!authenticated.value || !apps.value.some((a) => a.dockerContainer)) {
    appStatus.value = {}
    return
  }
  try {
    const data = await apiFetch('/api/apps/status')
    appStatus.value = data.apps || {}
  } catch {
    // keep the last known state
  }
}

// Only stopped / broken apps get a dot; running ones stay clean.
function statusOf(app) {
  const st = appStatus.value[app.id]?.state
  return st && st !== 'running' ? st : ''
}

function startStatusPolling() {
  clearInterval(statusTimer)
  loadAppStatus()
  statusTimer = setInterval(() => {
    if (document.visibilityState === 'visible') loadAppStatus()
  }, 30000)
}

document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'visible' && authenticated.value) loadAppStatus()
})

watch(() => [authenticated.value, apps.value], ([on]) => {
  if (on) startStatusPolling()
  else clearInterval(statusTimer)
})

// Apps created from the Docker window (Add to Home).
watch(appsChanged, () => loadBootstrap())

// Docker window closed: something may have been started / stopped there.
watch(showDocker, (on) => { if (!on) loadAppStatus() })

function openUrl(app, win) {
  if (win) {
    win.opener = null
    win.location.href = app.url
  } else if (app.openNewTab !== false) {
    window.open(app.url, '_blank', 'noopener,noreferrer')
  } else {
    window.location.href = app.url
  }
}

async function launchApp(app) {
  if (!app?.url) return
  const st = appStatus.value[app.id]
  if (st && (st.state === 'stopped') && st.containerId) {
    const ok = await confirmDialog({
      title: `${app.name} is stopped`,
      message: `Its container "${st.container}" is not running. Start it and open ${app.name}?`,
      confirmText: 'Start & Open',
    })
    if (!ok) return
    // Open the tab right away (still counts as a user click), point it at the app once started.
    const win = app.openNewTab !== false ? window.open('', '_blank') : null
    const pending = toast.progress(`Starting ${app.name}…`, { name: app.name })
    try {
      await apiFetch(`/api/docker/containers/${encodeURIComponent(st.containerId)}/start`, { method: 'POST' })
      await new Promise((r) => setTimeout(r, 1500)) // give the service a moment to listen
      toast.dismiss(pending)
      appStatus.value = { ...appStatus.value, [app.id]: { ...st, state: 'running' } }
      openUrl(app, win)
      loadAppStatus()
    } catch (e) {
      win?.close()
      toast.error(`Could not start ${app.name}: ${e.message}`, { replace: pending })
    }
    return
  }
  openUrl(app, null)
}

// target: 'home' | 'files' | 'docker' | 'settings' | { name: 'docker', tab?, project? } | { name: 'settings', tab?, action?: 'add'|'edit', app? }
function openTarget(target) {
  if (!target) return
  const t = typeof target === 'string' ? { name: target } : target
  showLaunchpad.value = false
  // One window at a time; the others are only hidden and keep their state.
  showSettings.value = t.name === 'settings'
  showDocker.value = t.name === 'docker'
  showFiles.value = t.name === 'files'
  if (t.tab && t.name === 'docker') dockerRef.value.goTo(t.tab)
  if (t.project) dockerRef.value.openFromHome(t.project)
  if (t.name === 'settings') {
    nextTick(() => {
      const m = settingsRef.value
      if (!m) return
      if (t.tab) m.openTab(t.tab)
      if (t.action === 'add') {
        m.openTab('apps')
        m.openAddApp()
      } else if (t.action === 'edit' && t.app) {
        m.openTab('apps')
        m.openEditApp(t.app)
      }
    })
  }
}

// Phone: tapping the open tab again leaves its detail page.
function goPhone(name) {
  if (name === 'docker' && showDocker.value) dockerRef.value?.goTo()
  else openTarget(name)
}

// Session gone (expired, password changed elsewhere): close everything, show the login page.
function handleLoggedOut() {
  if (!authenticated.value) return
  authenticated.value = false
  setCsrfToken('')
  showSettings.value = false
  showDocker.value = false
  showFiles.value = false
  showLaunchpad.value = false
  apps.value = []
  loadBootstrap()
}

async function setPinned(app, pinned) {
  try {
    await apiFetch(`/api/apps/${app.id}/pin`, { method: 'POST', body: JSON.stringify({ pinned }) })
    toast.success(pinned ? `${app.name} pinned to Dock` : `${app.name} removed from Dock`, { name: app.name })
    await loadBootstrap()
  } catch (e) {
    toast.error(e.message || 'Failed to update app')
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
    toast.success(`${app.name} deleted`, { name: app.name })
    await loadBootstrap()
  } catch (e) {
    toast.error(e.message || 'Delete failed')
  }
}

function appContextMenu(ev, app) {
  openContextMenu(ev, [
    { label: 'Open', icon: 'link', action: () => launchApp(app) },
    { label: 'Open in New Tab', icon: 'tab', action: () => window.open(app.url, '_blank', 'noopener,noreferrer') },
    { sep: true },
    { label: 'Edit…', icon: 'edit', action: () => openTarget({ name: 'settings', action: 'edit', app }) },
    // The Dock does not exist on a phone.
    !isPhone.value && (app.pinned
      ? { label: 'Unpin from Dock', icon: 'unpin', action: () => setPinned(app, false) }
      : { label: 'Pin to Dock', icon: 'pin', action: () => setPinned(app, true) }),
    { sep: true },
    { label: 'Delete…', icon: 'trash', danger: true, action: () => deleteApp(app) },
  ])
}

function desktopContextMenu(ev) {
  openContextMenu(ev, [
    { label: 'Open Launchpad', icon: 'overview', action: () => { showLaunchpad.value = true } },
    { sep: true },
    { label: 'Add App…', icon: 'plus', action: () => openTarget({ name: 'settings', action: 'add' }) },
    { label: 'Change Wallpaper…', icon: 'image', action: () => openTarget({ name: 'settings', tab: 'personalize' }) },
    { sep: true },
    { label: 'Files', icon: 'folder', action: () => openTarget('files') },
    { label: 'Docker', icon: 'containers', action: () => openTarget('docker') },
    { label: 'Settings', icon: 'settings', action: () => openTarget('settings') },
    { sep: true },
    { label: 'Refresh', icon: 'restart', action: () => window.location.reload() },
    { sep: true },
    { label: 'Sign Out', icon: 'logout', action: signOut },
  ])
}

// Signs out this browser only; other devices stay signed in.
async function signOut() {
  try {
    await apiFetch('/api/auth/logout', { method: 'POST' })
  } catch { /* the session may already be gone */ }
  handleLoggedOut()
}

// Replace the browser menu everywhere except where copy/paste matters.
const NATIVE_MENU = 'input, textarea, select, [contenteditable="true"], pre, code, a[href], .xterm, .selectable, .textLayer'
const DESKTOP_SURFACE = ['wallpaper-img', 'wallpaper-dim', 'dock-shell', 'dock', 'dock-sep']

function onContextMenu(ev) {
  const t = ev.target
  if (!(t instanceof Element)) return
  if (t.closest(NATIVE_MENU)) return
  ev.preventDefault()
  if (!authenticated.value || isPhone.value) return
  if (t === desktopRef.value || DESKTOP_SURFACE.some((c) => t.classList.contains(c))) {
    desktopContextMenu(ev)
  }
}

function toggleLaunchpad() {
  if (!showLaunchpad.value) {
    showSettings.value = false
    showDocker.value = false
    showFiles.value = false
  }
  showLaunchpad.value = !showLaunchpad.value
}

useEscape(() => showLaunchpad.value, () => { showLaunchpad.value = false })

function onKeyDown(ev) {
  if (!authenticated.value || ev.key === 'Escape') return
  const tag = (ev.target?.tagName || '').toLowerCase()
  const typing = tag === 'input' || tag === 'textarea' || tag === 'select'
  if (!typing && !windowOpen.value) {
    if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 'k') {
      ev.preventDefault()
      showLaunchpad.value = !showLaunchpad.value
    } else if (ev.key === ' ') {
      ev.preventDefault()
      showLaunchpad.value = !showLaunchpad.value
    }
  }
}

onMounted(() => {
  setUnauthorizedHandler(handleLoggedOut)
  loadBootstrap()
  window.addEventListener('keydown', onKeyDown)
  window.addEventListener('contextmenu', onContextMenu)
})

onUnmounted(() => {
  if (slideTimer) clearInterval(slideTimer)
  window.removeEventListener('keydown', onKeyDown)
  window.removeEventListener('contextmenu', onContextMenu)
})
</script>

<template>
  <div ref="desktopRef" class="desktop">
    <Transition name="wp-fade">
      <img
        v-if="activeWallpaper && !(isPhone && authenticated)"
        :key="activeWallpaper"
        :src="activeWallpaper"
        class="wallpaper-img"
        :style="wallpaperStyle"
        alt=""
      />
    </Transition>
    <div class="wallpaper-dim" :style="{ opacity: dimOpacity }"></div>

    <footer v-if="authenticated && !isPhone" class="dock-shell" :class="{ 'over-window': windowOpen }">
      <div class="dock">
        <!-- Launchpad (3x3 grid) -->
        <button class="dock-btn" data-label="ALL" @click="toggleLaunchpad">
          <div class="system-tile all-tile">
            <svg viewBox="0 0 24 24" width="26" height="26" aria-hidden="true">
              <rect x="3" y="3" width="4.6" height="4.6" rx="1.2" fill="#f87171" />
              <rect x="9.7" y="3" width="4.6" height="4.6" rx="1.2" fill="#fbbf24" />
              <rect x="16.4" y="3" width="4.6" height="4.6" rx="1.2" fill="#34d399" />
              <rect x="3" y="9.7" width="4.6" height="4.6" rx="1.2" fill="#60a5fa" />
              <rect x="9.7" y="9.7" width="4.6" height="4.6" rx="1.2" fill="#a78bfa" />
              <rect x="16.4" y="9.7" width="4.6" height="4.6" rx="1.2" fill="#f472b6" />
              <rect x="3" y="16.4" width="4.6" height="4.6" rx="1.2" fill="#38bdf8" />
              <rect x="9.7" y="16.4" width="4.6" height="4.6" rx="1.2" fill="#4ade80" />
              <rect x="16.4" y="16.4" width="4.6" height="4.6" rx="1.2" fill="#fb923c" />
            </svg>
          </div>
        </button>

        <div class="dock-sep" v-if="pinnedApps.length"></div>

        <button
          v-for="app in pinnedApps"
          :key="app.id"
          class="dock-btn"
          :data-label="app.name"
          @click="launchApp(app)"
          @contextmenu="appContextMenu($event, app)"
        >
          <AppIcon :icon="app.icon" :name="app.name" :size="46" :status="statusOf(app)" />
        </button>

        <div class="dock-sep"></div>

        <!-- Files -->
        <button class="dock-btn" data-label="Files" @click="openTarget('files')">
          <SystemTile name="files" />
        </button>

        <!-- Docker -->
        <button class="dock-btn" data-label="Docker" @click="openTarget('docker')">
          <SystemTile name="docker" />
        </button>

        <!-- Settings -->
        <button class="dock-btn" data-label="Settings" @click="openTarget('settings')">
          <SystemTile name="settings" />
        </button>
      </div>
    </footer>

    <LoginScreen
      v-if="ready && !authenticated"
      :setup-required="setupRequired"
      :setup-token-required="setupTokenRequired"
      :title="settings.site_title || 'YRM Docker'"
      @authenticated="loadBootstrap"
    />

    <template v-if="authenticated">
    <template v-if="isPhone">
      <PhoneHome
        :active="!windowOpen"
        :title="settings.site_title || 'YRM Docker'"
        :apps="apps"
        :status-of="statusOf"
        @go="openTarget"
        @launch="launchApp"
        @app-context="appContextMenu"
      />
      <PhoneBar :active="phoneTab" @go="goPhone" />
    </template>

    <LaunchpadOverlay
      v-else
      :open="showLaunchpad"
      :apps="apps"
      :status-of="statusOf"
      @close="showLaunchpad = false"
      @launch="launchApp"
      @app-context="appContextMenu"
    />

    <SettingsModal
      ref="settingsRef"
      :open="showSettings"
      :apps="apps"
      :settings="settings"
      @close="showSettings = false"
      @refresh="loadBootstrap"
      @logged-out="handleLoggedOut"
    />

    <DockerModal
      ref="dockerRef"
      :open="showDocker"
      @close="showDocker = false"
    />

    <FilesModal
      :open="showFiles"
      @close="showFiles = false"
    />
    </template>

    <TransferPanel v-if="authenticated" />
    <MusicCard v-if="authenticated" />
    <ConfirmDialog />
    <MenuHost />
    <ToastHost />
  </div>
</template>

<style>
* {
  box-sizing: border-box;
  margin: 0;
  padding: 0;
}
html, body, #app {
  height: 100%;
  overflow: hidden;
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  background: radial-gradient(circle at 20% 20%, #1d2b4a, #0b101b 70%);
  color: #f3f6fc;
  -webkit-user-select: none;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}
/* Keep copyable: form fields, logs/output and code paths. */
input, textarea, select, [contenteditable="true"], pre, code {
  -webkit-user-select: text;
  user-select: text;
}
.desktop {
  position: relative;
  height: 100%;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  padding: 18px 22px 18px;
}
.wallpaper-img {
  position: fixed;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  z-index: 0;
  pointer-events: none;
  transition: filter 0.2s ease;
}
.wp-fade-enter-active, .wp-fade-leave-active {
  transition: opacity 1.2s ease;
}
.wp-fade-enter-from, .wp-fade-leave-to {
  opacity: 0;
}
.wallpaper-dim {
  position: fixed;
  inset: 0;
  background: #000;
  z-index: 1;
  pointer-events: none;
  transition: opacity 1.2s ease;
}
.dock-shell {
  position: relative;
  z-index: 10;
  display: flex;
  justify-content: center;
}
/* Above the window backdrop so the Dock can switch windows. */
.dock-shell.over-window { z-index: 65; }
.dock {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  border-radius: 22px;
  background: rgba(20, 25, 38, 0.48);
  border: 1px solid rgba(255, 255, 255, 0.18);
  backdrop-filter: blur(24px) saturate(140%);
  box-shadow: 0 14px 36px rgba(0, 0, 0, 0.42);
  max-width: calc(100vw - 32px);
  overflow-x: auto;
}
.dock-btn {
  position: relative;
  background: none;
  border: none;
  padding: 0;
  cursor: pointer;
  transition: transform 0.16s cubic-bezier(0.22, 1, 0.36, 1);
}
.dock-btn:hover {
  transform: translateY(-7px) scale(1.14);
}
.dock-btn:hover::after {
  content: attr(data-label);
  position: fixed;
  transform: translate(-50%, -12px);
  bottom: 78px;
  background: rgba(15, 19, 30, 0.88);
  border: 1px solid rgba(255, 255, 255, 0.16);
  color: #fff;
  font-size: 11px;
  padding: 4px 9px;
  border-radius: 8px;
  white-space: nowrap;
  pointer-events: none;
}
.system-tile {
  width: 46px;
  height: 46px;
  border-radius: 26%;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 6px 16px rgba(0, 0, 0, 0.35), inset 0 1px 0 rgba(255, 255, 255, 0.25);
}
.all-tile {
  background: linear-gradient(145deg, rgba(255, 255, 255, 0.22), rgba(148, 163, 184, 0.14));
  border: 1px solid rgba(255, 255, 255, 0.25);
}
.dock-sep {
  width: 1px;
  height: 30px;
  background: rgba(255, 255, 255, 0.2);
  flex-shrink: 0;
}
</style>
