<script setup>
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { apiFetch, setCsrfToken, setUnauthorizedHandler } from './lib/api'
import AppIcon from './components/AppIcon.vue'
import LaunchpadOverlay from './components/LaunchpadOverlay.vue'
import SettingsModal from './components/SettingsModal.vue'
import DockerModal from './components/DockerModal.vue'
import FilesModal from './components/FilesModal.vue'
import AppWindow from './components/AppWindow.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ToastHost from './components/ToastHost.vue'
import FileLayers from './components/files/FileLayers.vue'
import TransferPanel from './components/files/TransferPanel.vue'
import MusicCard from './components/files/MusicCard.vue'
import MenuHost from './components/MenuHost.vue'
import LoginScreen from './components/LoginScreen.vue'
import SystemTile from './components/SystemTile.vue'
import { resumeJobs } from './components/files/jobs'
import { toast } from './lib/toast'
import { takeUpdateResult } from './lib/about'
import { loadServerAddress } from './lib/serverAddress'
import { confirmDialog } from './lib/confirm'
import { endSession } from './lib/account'
import { appsChanged, deleteApp, fillIcon } from './lib/homeApps'
import { categories } from './lib/categories'
import { useDockDrag } from './lib/dockDrag'
import { openContextMenu } from './lib/menu'
import { canEmbed, opensInWindow } from './lib/builtInWindow'
import { closeAllTabs, hasTab, pruneTabs, selectTab, tabs } from './lib/appTabs'
import { useEscape } from './lib/escape'
import { isPhone } from './lib/phone'
import { frameOf, frameStyle } from './lib/wallpaper'

// Its own file: a desktop never downloads it, a phone starts right away.
const loadPhone = () => import('./components/phone/PhoneApp.vue')
const PhoneApp = defineAsyncComponent(loadPhone)
if (isPhone.value) loadPhone().catch(() => {})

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
const embeddable = (app) => canEmbed(app, window.location.href, isPhone.value)
// An app that already has a tab goes back to it, whatever it is set to.
const inWindow = (app) => embeddable(app) && (hasTab(app.id) || opensInWindow(app, window.location.href))
// The built-in window with its app tabs. Like the other windows it is only hidden while
// another one is shown or when minimized; closing it ends the apps in it.
const showApp = ref(false)
watch(() => tabs.value.length, (n) => { if (!n) showApp.value = false })
const windowOpen = computed(() => showSettings.value || showDocker.value || showFiles.value || showApp.value)
const settingsRef = ref(null)
const phoneRef = ref(null)
const phoneTab = computed(() => (showDocker.value ? 'docker' : showFiles.value ? 'files' : showSettings.value ? 'settings' : 'home'))
const desktopRef = ref(null)

// Until the first bootstrap returns we show nothing, to avoid flashing the login page.
const ready = ref(false)
const setupRequired = ref(false)
const setupTokenRequired = ref(false)

// Open apps that are not pinned are in the Dock until their tab is closed.
// A new one waits until the window has been drawn: that takes as long as the icon's
// animation, which would be over before it shows.
const dockTabs = ref(tabs.value.map((t) => t.id))
const whenIdle = window.requestIdleCallback || ((fn) => setTimeout(fn, 300))
watch(() => tabs.value.map((t) => t.id), (ids) => {
  dockTabs.value = dockTabs.value.filter((id) => ids.includes(id))
  if (ids.length > dockTabs.value.length) {
    setTimeout(() => whenIdle(() => { dockTabs.value = tabs.value.map((t) => t.id) }, { timeout: 500 }), 100)
  }
})
const dockApps = computed(() => [
  ...apps.value.filter((a) => a.pinned),
  ...dockTabs.value.map((id) => apps.value.find((a) => a.id === id)).filter((a) => a && !a.pinned),
])

// The name above the icon under the mouse. Outside .dock, which cuts off what leaves it.
const dockLabel = ref(null) // { text, x }
let hovered = null
let labelTimer = 0
// It waits until the mouse stays on an icon; once there, it goes along to the next ones.
function hoverDock(ev) {
  if (ev.pointerType !== 'mouse') return
  const btn = ev.target.closest('.dock-btn')
  if (btn === hovered) return
  hovered = btn
  clearTimeout(labelTimer)
  if (!btn) {
    labelTimer = setTimeout(hideDockLabel, 150) // the gap between two icons
    return
  }
  const icon = btn.getBoundingClientRect()
  const label = { text: btn.dataset.label, x: icon.left + icon.width / 2 - ev.currentTarget.parentElement.getBoundingClientRect().left }
  if (dockLabel.value) dockLabel.value = label
  else labelTimer = setTimeout(() => { dockLabel.value = label }, 300)
}
function hideDockLabel() {
  clearTimeout(labelTimer)
  dockLabel.value = null
}
function leaveDock() {
  hovered = null
  hideDockLabel()
}
watch(dockApps, hideDockLabel)

// Apps that are only there while open are not sorted: they have no place to keep.
const dockDrag = useDockDrag(() => apps.value.filter((a) => a.pinned).map((a) => a.id), async (ids) => {
  apps.value = [...ids.map((id) => apps.value.find((a) => a.id === id)), ...apps.value.filter((a) => !a.pinned)]
  try {
    await apiFetch('/api/apps/dock-order', { method: 'POST', body: JSON.stringify({ ids }) })
  } catch (e) {
    toast.error(`Could not save the Dock: ${e.message}`)
    loadBootstrap()
  }
})
const { settling: dockSettling, dragging: dockDragging } = dockDrag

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
  categories.value = data.categories || []
  if (authenticated.value) pruneTabs((id) => canEmbed(apps.value.find((a) => a.id === id), window.location.href))
  wallpapers.value = data.wallpapers || []
  resetSlideTimer()
  if (authenticated.value) loadServerAddress(settings.value.server_address)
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

watch(appsChanged, () => loadBootstrap())

// Docker window closed: something may have been started / stopped there.
watch(showDocker, (on) => { if (!on) loadAppStatus() })

const openTab = (app) => window.open(app.url, '_blank', 'noopener,noreferrer')

function openUrl(app, win, asWindow) {
  fillIcon(app)
  if (win) {
    win.opener = null
    win.location.href = app.url
  } else if (asWindow) {
    selectTab(app.id)
    openTarget('app')
  } else {
    openTab(app)
  }
}

function closeAppWindow() {
  showApp.value = false
  closeAllTabs()
}

async function launchApp(app, asWindow = inWindow(app)) {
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
    const win = asWindow ? null : window.open('', '_blank')
    const pending = toast.progress(`Starting ${app.name}…`, { name: app.name })
    try {
      await apiFetch(`/api/docker/containers/${encodeURIComponent(st.containerId)}/start`, { method: 'POST' })
      await new Promise((r) => setTimeout(r, 1500)) // give the service a moment to listen
      toast.dismiss(pending)
      appStatus.value = { ...appStatus.value, [app.id]: { ...st, state: 'running' } }
      openUrl(app, win, asWindow)
      loadAppStatus()
    } catch (e) {
      win?.close()
      toast.error(`Could not start ${app.name}: ${e.message}`, { replace: pending })
    }
    return
  }
  openUrl(app, null, asWindow)
}

// target: 'home' | 'files' | 'docker' | 'settings' | 'app' | { name: 'settings', tab?, action?: 'add'|'edit', app? }
function openTarget(target) {
  if (!target) return
  const t = typeof target === 'string' ? { name: target } : target
  showLaunchpad.value = false
  // One window at a time; the others are only hidden and keep their state.
  showSettings.value = t.name === 'settings'
  showDocker.value = t.name === 'docker'
  showFiles.value = t.name === 'files'
  showApp.value = t.name === 'app'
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

// Session gone (expired, password changed elsewhere): close everything, show the login page.
function handleLoggedOut() {
  if (!authenticated.value) return
  authenticated.value = false
  setCsrfToken('')
  showSettings.value = false
  showDocker.value = false
  showFiles.value = false
  closeAppWindow()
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

function appContextMenu(ev, app) {
  openContextMenu(ev, [
    { label: 'Open', icon: 'link', action: () => launchApp(app) },
    // The way Open does not use.
    inWindow(app)
      ? { label: 'Open in New Tab', icon: 'tab', action: () => openUrl(app, null, false) }
      : embeddable(app) && { label: 'Open in Built-in Window', icon: 'window', action: () => launchApp(app, true) },
    { sep: true },
    { label: 'Edit…', icon: 'edit', action: () => (isPhone.value ? phoneRef.value.editApp(app) : openTarget({ name: 'settings', action: 'edit', app })) },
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

async function signOut() {
  await endSession()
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
    showApp.value = false
  }
  showLaunchpad.value = !showLaunchpad.value
}

useEscape(() => showLaunchpad.value, () => { showLaunchpad.value = false })

function onKeyDown(ev) {
  if (!authenticated.value || isPhone.value || ev.key === 'Escape') return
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
        v-if="activeWallpaper && !isPhone"
        :key="activeWallpaper"
        :src="activeWallpaper"
        class="wallpaper-img"
        :style="wallpaperStyle"
        alt=""
      />
    </Transition>
    <div v-if="!isPhone" class="wallpaper-dim" :style="{ opacity: dimOpacity }"></div>

    <footer v-if="authenticated && !isPhone" class="dock-shell" :class="{ 'over-window': windowOpen }">
      <Transition name="dock-label">
        <div v-if="dockLabel && !dockDragging" class="dock-label" :style="{ left: `${dockLabel.x}px` }">{{ dockLabel.text }}</div>
      </Transition>
      <div class="dock" :class="{ dragging: dockDragging, settling: dockSettling }" @dragstart.prevent @pointerover="hoverDock" @pointerleave="leaveDock" @pointerdown="hideDockLabel" @scroll="hideDockLabel">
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

        <TransitionGroup name="dock-app">
        <div v-if="dockApps.length" key="sep" class="dock-sep"></div>

        <button
          v-for="app in dockApps"
          :key="app.id"
          class="dock-btn dock-app"
          :class="{ running: hasTab(app.id) }"
          :style="dockDrag.styleOf(app.id)"
          :data-label="app.name"
          :data-sortable="app.pinned || null"
          @pointerdown="dockDrag.start($event, app.id)"
          @click="launchApp(app)"
          @contextmenu="appContextMenu($event, app)"
        >
          <AppIcon :icon="app.icon" :name="app.name" :size="46" :status="statusOf(app)" />
        </button>
        </TransitionGroup>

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
    <PhoneApp
      v-if="isPhone"
      ref="phoneRef"
      :tab="phoneTab"
      :title="settings.site_title || 'YRM Docker'"
      :apps="apps"
      :status-of="statusOf"
      @go="openTarget"
      @launch="launchApp"
      @app-context="appContextMenu"
      @refresh="loadBootstrap"
      @logged-out="handleLoggedOut"
    />
    <template v-else>
      <LaunchpadOverlay
        :open="showLaunchpad"
        :apps="apps"
        :status-of="statusOf"
        @close="showLaunchpad = false"
        @launch="launchApp"
        @app-context="appContextMenu"
      />
      <DockerModal :open="showDocker" @close="showDocker = false" />
      <FilesModal :open="showFiles" @close="showFiles = false" />
      <AppWindow v-if="tabs.length" :open="showApp" :apps="apps" @minimize="showApp = false" @close="closeAppWindow" />
      <SettingsModal
        ref="settingsRef"
        :open="showSettings"
        :apps="apps"
        :settings="settings"
        @close="showSettings = false"
        @refresh="loadBootstrap"
        @logged-out="handleLoggedOut"
      />
    </template>
    </template>

    <template v-if="authenticated">
      <FileLayers />
      <TransferPanel />
      <MusicCard />
    </template>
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
.dock-app { flex: none; width: 46px; }
.dock-app::before {
  content: '';
  position: absolute;
  bottom: -6px;
  left: calc(50% - 8px);
  width: 16px;
  height: 3px;
  border-radius: 99px;
  background: rgba(255, 255, 255, 0.85);
  opacity: 0;
  transition: opacity 0.2s ease;
}
.dock-app.running::before { opacity: 1; }
.dock-btn:hover {
  transform: translateY(-4px) scale(1.08); /* stays inside .dock, which cuts off the rest */
}
/* The icon being dragged decides what moves, not the one the mouse happens to be over. */
.dock.dragging .dock-btn { cursor: grabbing; }
.dock.dragging .dock-btn:not(.dock-app):hover { transform: none; }
.dock.settling .dock-app { transition: none; }
.dock-label {
  position: absolute;
  bottom: calc(100% + 12px);
  transform: translateX(-50%);
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: 6px 13px;
  border-radius: 10px;
  background: rgba(38, 45, 62, 0.78);
  backdrop-filter: blur(18px) saturate(140%);
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.35), inset 0 0 0 1px rgba(255, 255, 255, 0.07);
  color: #fff;
  font-size: 13px;
  font-weight: 500;
  line-height: 1.35;
  white-space: nowrap;
  pointer-events: none;
  transition: left 0.18s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.15s ease, transform 0.15s ease;
}
.dock-label-enter-from { opacity: 0; transform: translate(-50%, 5px); }
.dock-label-leave-active { transition-duration: 0.1s; }
.dock-label-leave-to { opacity: 0; }
/* An icon grows in and out, and the Dock widens with it: -10px takes the gap along. */
.dock-app-enter-active, .dock-app-leave-active {
  transition: width 0.22s ease, margin 0.22s ease, opacity 0.22s ease, transform 0.22s ease;
  pointer-events: none;
}
.dock-app-enter-from, .dock-app-leave-to {
  width: 0;
  margin-right: -10px;
  opacity: 0;
  transform: scale(0.3);
}
@media (prefers-reduced-motion: reduce) {
  .dock-app-enter-active, .dock-app-leave-active, .dock-label { transition: none; }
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
