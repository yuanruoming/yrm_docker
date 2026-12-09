<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { apiFetch, setCsrfToken } from './lib/api'
import AppIcon from './components/AppIcon.vue'
import LaunchpadOverlay from './components/LaunchpadOverlay.vue'
import SettingsModal from './components/SettingsModal.vue'
import DockerModal from './components/DockerModal.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ToastHost from './components/ToastHost.vue'
import MenuHost from './components/MenuHost.vue'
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
const showLogin = ref(false)
const pendingTarget = ref(null)
const settingsRef = ref(null)
const desktopRef = ref(null)

const setupRequired = ref(false)
const setupTokenRequired = ref(false)
const showSetup = ref(false)
const setupForm = ref({ username: '', password: '', confirm: '', token: '' })
const setupError = ref('')
const setupBusy = ref(false)

const username = ref('')
const password = ref('')
const rememberMe = ref(true)
const loginError = ref('')
const loginBusy = ref(false)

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
  const data = await apiFetch('/api/bootstrap')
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

// target: 'settings' | 'docker' | { name: 'settings', tab?, action?: 'add'|'edit', app? } | { name: 'run', fn }
function openTarget(target) {
  if (!target) return
  const t = typeof target === 'string' ? { name: target } : target
  if (t.name === 'run') {
    t.fn?.()
    return
  }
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

// Run fn now if unlocked, otherwise after login/setup.
function requireAuth(fn) {
  openProtected({ name: 'run', fn })
}

function openProtected(target) {
  if (!authenticated.value) {
    pendingTarget.value = target
    if (setupRequired.value) {
      setupError.value = ''
      setupForm.value = { username: '', password: '', confirm: '', token: '' }
      showSetup.value = true
    } else {
      loginError.value = ''
      showLogin.value = true
    }
    return
  }
  openTarget(target)
}

function finishAuth(data) {
  authenticated.value = true
  setupRequired.value = false
  setCsrfToken(data.csrfToken || '')
  const target = pendingTarget.value
  pendingTarget.value = null
  openTarget(target)
}

async function handleLogin() {
  if (loginBusy.value) return
  loginError.value = ''
  loginBusy.value = true
  try {
    const data = await apiFetch('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username: username.value.trim(), password: password.value, remember: rememberMe.value }),
    })
    password.value = ''
    showLogin.value = false
    finishAuth(data)
  } catch (e) {
    if (e.status === 409) {
      // Server says no admin exists yet: switch to Initial Setup.
      showLogin.value = false
      setupRequired.value = true
      openProtected(pendingTarget.value || 'settings')
      return
    }
    loginError.value = e.message || 'Login failed'
  } finally {
    loginBusy.value = false
  }
}

async function handleSetup() {
  if (setupBusy.value) return
  setupError.value = ''
  const f = setupForm.value
  if (!f.username.trim()) {
    setupError.value = 'Username is required'
    return
  }
  if (/\s/.test(f.username.trim())) {
    setupError.value = 'Username cannot contain spaces'
    return
  }
  if (f.password.length < 8) {
    setupError.value = 'Password must be at least 8 characters'
    return
  }
  if (f.password !== f.confirm) {
    setupError.value = 'Passwords do not match'
    return
  }
  setupBusy.value = true
  try {
    const data = await apiFetch('/api/auth/setup', {
      method: 'POST',
      body: JSON.stringify({ username: f.username.trim(), password: f.password, setupToken: f.token.trim() }),
    })
    setupForm.value = { username: '', password: '', confirm: '', token: '' }
    showSetup.value = false
    toast.success('Admin account created')
    finishAuth(data)
  } catch (e) {
    if (e.status === 403) {
      // Someone already finished setup: fall back to normal login.
      showSetup.value = false
      setupRequired.value = false
      loginError.value = 'Setup was already completed. Please log in.'
      showLogin.value = true
      return
    }
    setupError.value = e.message || 'Setup failed'
  } finally {
    setupBusy.value = false
  }
}

function handleLoggedOut() {
  authenticated.value = false
  setCsrfToken('')
  showSettings.value = false
  showDocker.value = false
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
    { label: 'Edit…', icon: 'edit', action: () => openProtected({ name: 'settings', action: 'edit', app }) },
    app.pinned
      ? { label: 'Unpin from Dock', icon: 'unpin', action: () => requireAuth(() => setPinned(app, false)) }
      : { label: 'Pin to Dock', icon: 'pin', action: () => requireAuth(() => setPinned(app, true)) },
    { sep: true },
    { label: 'Delete…', icon: 'trash', danger: true, action: () => requireAuth(() => deleteApp(app)) },
  ])
}

function desktopContextMenu(ev) {
  openContextMenu(ev, [
    { label: 'Open Launchpad', icon: 'overview', action: () => { showLaunchpad.value = true } },
    { sep: true },
    { label: 'Add App…', icon: 'plus', action: () => openProtected({ name: 'settings', action: 'add' }) },
    { label: 'Change Wallpaper…', icon: 'image', action: () => openProtected({ name: 'settings', tab: 'personalize' }) },
    { sep: true },
    { label: 'Docker', icon: 'containers', action: () => openProtected('docker') },
    { label: 'Settings', icon: 'settings', action: () => openProtected('settings') },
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
  if (t === desktopRef.value || DESKTOP_SURFACE.some((c) => t.classList.contains(c))) {
    desktopContextMenu(ev)
  }
}

function onKeyDown(ev) {
  if (ev.key === 'Escape') {
    showLaunchpad.value = false
    showLogin.value = false
    showSetup.value = false
    return
  }
  const tag = (ev.target?.tagName || '').toLowerCase()
  const typing = tag === 'input' || tag === 'textarea' || tag === 'select'
  if (!typing && !showSettings.value && !showDocker.value && !showLogin.value && !showSetup.value) {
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

    <footer class="dock-shell">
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
        <button class="dock-btn" data-label="Docker" @click="openProtected('docker')">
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
        <button class="dock-btn" data-label="Settings" @click="openProtected('settings')">
          <div class="system-tile settings-tile">
            <svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="#e2e8f0" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="12" cy="12" r="3" />
              <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
            </svg>
          </div>
        </button>
      </div>
    </footer>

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

    <ConfirmDialog />
    <MenuHost />
    <ToastHost />

    <div v-if="showLogin" class="modal-backdrop">
      <form class="modal-card" @submit.prevent="handleLogin">
        <h2>Unlock</h2>
        <input v-model="username" type="text" placeholder="Username" autocomplete="username" autocapitalize="off" spellcheck="false" autofocus required />
        <input v-model="password" type="password" placeholder="Password" autocomplete="current-password" required />
        <label class="remember">
          <input v-model="rememberMe" type="checkbox" />
          <span>Remember me</span>
        </label>
        <p v-if="loginError" class="error">{{ loginError }}</p>
        <div class="modal-actions">
          <button type="button" class="pill-btn secondary" @click="showLogin = false">Cancel</button>
          <button type="submit" class="pill-btn primary" :disabled="loginBusy">{{ loginBusy ? 'Unlocking…' : 'Unlock' }}</button>
        </div>
      </form>
    </div>

    <div v-if="showSetup" class="modal-backdrop">
      <form class="modal-card setup-card" @submit.prevent="handleSetup">
        <h2>Initial Setup</h2>
        <p class="hint">No admin account exists yet. Create one to manage Settings and Docker.</p>
        <input v-model="setupForm.username" type="text" placeholder="Username" autocomplete="username" autocapitalize="off" spellcheck="false" autofocus required />
        <input v-model="setupForm.password" type="password" placeholder="Password (min 8 characters)" autocomplete="new-password" required />
        <input v-model="setupForm.confirm" type="password" placeholder="Confirm Password" autocomplete="new-password" required />
        <input v-if="setupTokenRequired" v-model="setupForm.token" type="text" placeholder="Setup Token (from container logs)" autocomplete="off" spellcheck="false" required />
        <p v-if="setupError" class="error">{{ setupError }}</p>
        <div class="modal-actions">
          <button type="button" class="pill-btn secondary" @click="showSetup = false">Cancel</button>
          <button type="submit" class="pill-btn primary" :disabled="setupBusy">{{ setupBusy ? 'Saving…' : 'Create Admin' }}</button>
        </div>
      </form>
    </div>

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
.modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
}
.modal-card {
  width: 320px;
  padding: 24px;
  border-radius: 20px;
  background: rgba(22, 28, 42, 0.92);
  border: 1px solid rgba(255, 255, 255, 0.16);
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.modal-card h2 { font-size: 18px; }
.modal-card input {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  outline: none;
}
.modal-actions { display: flex; justify-content: flex-end; gap: 8px; }
.pill-btn {
  border: 1px solid rgba(255, 255, 255, 0.2);
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
  padding: 6px 14px;
  border-radius: 999px;
  cursor: pointer;
  font-size: 13px;
}
.pill-btn.primary { background: #3b82f6; border-color: #60a5fa; }
.pill-btn.secondary { background: rgba(255, 255, 255, 0.08); }
.error { color: #fca5a5; font-size: 13px; }
.hint { color: rgba(255, 255, 255, 0.62); font-size: 12.5px; line-height: 1.5; }
.setup-card { width: 360px; }
.remember { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; color: rgba(255, 255, 255, 0.8); cursor: pointer; align-self: flex-start; }
.modal-card .remember input { width: auto; padding: 0; border: none; background: none; accent-color: #3b82f6; }
.pill-btn:disabled { opacity: 0.6; cursor: default; }
</style>
