<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { apiFetch, setCsrfToken, setUnauthorizedHandler } from './lib/api'
import AppIcon from './components/AppIcon.vue'
import LaunchpadOverlay from './components/LaunchpadOverlay.vue'
import SettingsModal from './components/SettingsModal.vue'
import DockerModal from './components/DockerModal.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ToastHost from './components/ToastHost.vue'
import MenuHost from './components/MenuHost.vue'
import LoginScreen from './components/LoginScreen.vue'
import { toast } from './lib/toast'
import { confirmDialog } from './lib/confirm'
import { openContextMenu } from './lib/menu'

const authenticated = ref(false)
const settings = ref({})
const apps = ref([])
const wallpapers = ref([])
const slideIndex = ref(0)
let slideTimer = null

const showLaunchpad = ref(false)
const showSettings = ref(false)
const showDocker = ref(false)
const settingsRef = ref(null)
const desktopRef = ref(null)

// Until the first bootstrap returns we show nothing, to avoid flashing the login page.
const ready = ref(false)
const setupRequired = ref(false)
const setupTokenRequired = ref(false)

const pinnedApps = computed(() => apps.value.filter((a) => a.pinned))

const wallpaperStyle = computed(() => {
  const blur = Number(settings.value.wallpaper_blur || 0)
  const posX = Number(settings.value.wallpaper_pos_x ?? 50)
  const posY = Number(settings.value.wallpaper_pos_y ?? 50)
  const scale = Number(settings.value.wallpaper_scale ?? 1)
  const effectiveScale = blur > 0 ? Math.max(scale, 1.04) : scale
  return {
    objectPosition: `${posX}% ${posY}%`,
    filter: blur > 0 ? `blur(${blur}px)` : 'none',
    transform: effectiveScale !== 1 ? `scale(${effectiveScale})` : 'none',
  }
})

const dimOpacity = computed(() => Number(settings.value.wallpaper_dim ?? 0.2))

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
}

function launchApp(app) {
  if (!app?.url) return
  if (app.openNewTab !== false) {
    window.open(app.url, '_blank', 'noopener,noreferrer')
  } else {
    window.location.href = app.url
  }
}

// target: 'settings' | 'docker' | { name: 'settings', tab?, action?: 'add'|'edit', app? }
function openTarget(target) {
  if (!target) return
  const t = typeof target === 'string' ? { name: target } : target
  showLaunchpad.value = false
  if (t.name === 'docker') showDocker.value = true
  if (t.name === 'settings') {
    showSettings.value = true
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
  showLaunchpad.value = false
  apps.value = []
  loadBootstrap()
}

async function setPinned(app, pinned) {
  try {
    await apiFetch(`/api/apps/${app.id}/pin`, { method: 'POST', body: JSON.stringify({ pinned }) })
    toast.success(pinned ? `${app.name} pinned to Dock` : `${app.name} removed from Dock`)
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
    toast.success(`${app.name} deleted`)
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
    app.pinned
      ? { label: 'Unpin from Dock', icon: 'unpin', action: () => setPinned(app, false) }
      : { label: 'Pin to Dock', icon: 'pin', action: () => setPinned(app, true) },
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
    { label: 'Docker', icon: 'containers', action: () => openTarget('docker') },
    { label: 'Settings', icon: 'settings', action: () => openTarget('settings') },
    { sep: true },
    { label: 'Refresh', icon: 'restart', action: () => window.location.reload() },
  ])
}

// Replace the browser menu everywhere except where copy/paste matters.
const NATIVE_MENU = 'input, textarea, select, [contenteditable="true"], pre, code, a[href], .xterm'
const DESKTOP_SURFACE = ['wallpaper-img', 'wallpaper-dim', 'dock-shell', 'dock', 'dock-sep']

function onContextMenu(ev) {
  const t = ev.target
  if (!(t instanceof Element)) return
  if (t.closest(NATIVE_MENU)) return
  ev.preventDefault()
  if (!authenticated.value) return
  if (t === desktopRef.value || DESKTOP_SURFACE.some((c) => t.classList.contains(c))) {
    desktopContextMenu(ev)
  }
}

function onKeyDown(ev) {
  if (!authenticated.value) return
  if (ev.key === 'Escape') {
    showLaunchpad.value = false
    return
  }
  const tag = (ev.target?.tagName || '').toLowerCase()
  const typing = tag === 'input' || tag === 'textarea' || tag === 'select'
  if (!typing && !showSettings.value && !showDocker.value) {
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
        v-if="activeWallpaper"
        :key="activeWallpaper"
        :src="activeWallpaper"
        class="wallpaper-img"
        :style="wallpaperStyle"
        alt=""
      />
    </Transition>
    <div class="wallpaper-dim" :style="{ opacity: dimOpacity }"></div>

    <footer v-if="authenticated" class="dock-shell">
      <div class="dock">
        <!-- Native macOS Launchpad 3x3 grid icon -->
        <button class="dock-btn" data-label="ALL" @click="showLaunchpad = !showLaunchpad">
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
          <AppIcon :icon="app.icon" :name="app.name" :size="46" />
        </button>

        <div class="dock-sep"></div>

        <!-- Docker Center Icon -->
        <button class="dock-btn" data-label="Docker" @click="openTarget('docker')">
          <div class="system-tile docker-tile">
            <svg viewBox="0 0 24 24" width="25" height="25" fill="none" stroke="#fff" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <rect x="4" y="10" width="3.5" height="3.2" rx="0.5" />
              <rect x="8.5" y="10" width="3.5" height="3.2" rx="0.5" />
              <rect x="13" y="10" width="3.5" height="3.2" rx="0.5" />
              <rect x="8.5" y="6" width="3.5" height="3.2" rx="0.5" />
              <path d="M2.5 14.5h16.2c1.8 0 2.8-1.2 2.8-2.8 0 0-1.2-.6-2.2-.2-.3-1.2-1.2-2-1.2-2s-1 .8-1 2c0 .6.2 1 .2 1H2.5c0 3.6 2.8 6.5 7.8 6.5 4.9 0 8.5-2.3 10.2-5.8" />
            </svg>
          </div>
        </button>

        <!-- Settings Icon -->
        <button class="dock-btn" data-label="Settings" @click="openTarget('settings')">
          <div class="system-tile settings-tile">
            <svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="#e2e8f0" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="12" cy="12" r="3" />
              <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
            </svg>
          </div>
        </button>
      </div>
    </footer>

    <LoginScreen
      v-if="ready && !authenticated"
      :setup-required="setupRequired"
      :setup-token-required="setupTokenRequired"
      :title="settings.site_title || 'YRM Home'"
      @authenticated="loadBootstrap"
    />

    <template v-if="authenticated">
    <LaunchpadOverlay
      :open="showLaunchpad"
      :apps="apps"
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
      :open="showDocker"
      @close="showDocker = false"
    />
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
}
.dock-shell {
  position: relative;
  z-index: 10;
  display: flex;
  justify-content: center;
}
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
.docker-tile { background: linear-gradient(145deg, #0ea5e9, #0369a1); }
.settings-tile { background: linear-gradient(145deg, #64748b, #334155); }
.dock-sep {
  width: 1px;
  height: 30px;
  background: rgba(255, 255, 255, 0.2);
  flex-shrink: 0;
}
</style>
