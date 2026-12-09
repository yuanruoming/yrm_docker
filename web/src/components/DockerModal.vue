<script setup>
import { computed, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import LogDrawer from './LogDrawer.vue'
import TerminalDrawer from './TerminalDrawer.vue'
import ComposeEditorModal from './ComposeEditorModal.vue'
import ComposeOutputDrawer from './ComposeOutputDrawer.vue'
import FolderPickerModal from './FolderPickerModal.vue'

const props = defineProps({
  open: Boolean,
})

const emit = defineEmits(['close'])

const tab = ref('overview')
const maximized = ref(false)
const loading = ref(false)
const errorMsg = ref('')
const statusMsg = ref('')

// Overview & Containers
const overview = ref({ available: false })
const stoppedList = ref([])
const containers = ref([])
const query = ref('')

// Compose
const composeProjects = ref([])
const defaultComposeRoot = ref('/docker')
const dockerHostInput = ref('unix:///var/run/docker.sock')
const stackRoots = ref([])
const showComposeEditor = ref(false)
const composeEditorIsNew = ref(true)
const editingComposeDir = ref('')
const showDefaultRootPicker = ref(false)
const composeOut = ref({ open: false, title: '', output: '', running: false })

// Images & Network
const images = ref([])
const showImagesMenu = ref(false)
const showPullModal = ref(false)
const pullImageRef = ref('')
const pulling = ref(false)
const networks = ref([])
const occupiedPorts = ref([])

// Drawers
const activeLogContainer = ref(null)
const showLogs = ref(false)
const activeTermContainer = ref(null)
const showTerm = ref(false)

const tabTitle = computed(() => tab.value.charAt(0).toUpperCase() + tab.value.slice(1))

const filteredCompose = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return composeProjects.value
  return composeProjects.value.filter((p) =>
    p.name.toLowerCase().includes(q) || (p.dir || '').toLowerCase().includes(q)
  )
})

const filteredContainers = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return containers.value
  return containers.value.filter((c) =>
    c.name.toLowerCase().includes(q) ||
    c.image.toLowerCase().includes(q) ||
    (c.composeProject || '').toLowerCase().includes(q)
  )
})

const filteredImages = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return images.value
  return images.value.filter((img) =>
    img.repoTags.some((t) => t.toLowerCase().includes(q)) || img.shortID.toLowerCase().includes(q)
  )
})

function formatBytes(bytes) {
  if (!bytes) return '0 MB'
  const gb = bytes / (1024 * 1024 * 1024)
  if (gb >= 1) return gb.toFixed(2) + ' GB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function notify(msg) {
  errorMsg.value = ''
  statusMsg.value = msg
  setTimeout(() => {
    if (statusMsg.value === msg) statusMsg.value = ''
  }, 2200)
}

async function loadData() {
  loading.value = true
  errorMsg.value = ''
  try {
    const [ov, comp, cfg] = await Promise.all([
      apiFetch('/api/docker/overview'),
      apiFetch('/api/docker/compose/projects'),
      apiFetch('/api/docker/compose/settings'),
    ])
    overview.value = ov.overview || { available: false }
    stoppedList.value = ov.stopped || []
    composeProjects.value = comp.projects || []
    defaultComposeRoot.value = cfg.defaultRoot || comp.defaultRoot || '/docker'
    dockerHostInput.value = cfg.dockerHost || 'unix:///var/run/docker.sock'
    stackRoots.value = cfg.roots || ['/docker']

    if (overview.value.available) {
      const [ct, imgs, nets] = await Promise.all([
        apiFetch('/api/docker/containers'),
        apiFetch('/api/docker/images'),
        apiFetch('/api/docker/networks'),
      ])
      containers.value = ct.containers || []
      images.value = imgs.images || []
      networks.value = nets.networks || []
      occupiedPorts.value = nets.ports || []
    } else {
      containers.value = []
      images.value = []
      networks.value = []
      occupiedPorts.value = []
    }
  } catch (e) {
    errorMsg.value = e.message || 'Failed to load Docker state'
  } finally {
    loading.value = false
  }
}

async function runContainerAction(c, action) {
  if (action === 'remove' && !(await confirmDialog({
    title: 'Delete container?',
    message: `"${c.name}" will be removed. This cannot be undone.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  errorMsg.value = ''
  try {
    await apiFetch(`/api/docker/containers/${encodeURIComponent(c.id)}/${action}`, { method: 'POST' })
    await loadData()
  } catch (e) {
    errorMsg.value = e.message || `Action ${action} failed`
  }
}

function openLogs(c) {
  activeLogContainer.value = c
  showLogs.value = true
}

function openTerminal(c) {
  activeTermContainer.value = c
  showTerm.value = true
}

function openComposeTerminal(p) {
  const match = containers.value.find(
    (c) => (c.composeProject || '').toLowerCase() === p.name.toLowerCase() && c.state === 'running'
  )
  if (!match) {
    errorMsg.value = `No running container in "${p.name}"`
    return
  }
  openTerminal(match)
}

function openNewCompose() {
  composeEditorIsNew.value = true
  editingComposeDir.value = ''
  showComposeEditor.value = true
}

function openEditCompose(p) {
  composeEditorIsNew.value = false
  editingComposeDir.value = p.dir
  showComposeEditor.value = true
}

async function readStreamResponse(res) {
  const reader = res.body?.getReader()
  if (!reader) return
  const decoder = new TextDecoder()
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    composeOut.value.output += decoder.decode(value, { stream: true })
  }
}

async function getCsrfHeader() {
  const me = await apiFetch('/api/auth/me')
  return me.csrfToken || ''
}

async function handleComposeSaved({ dir, filename, content, mode }) {
  showComposeEditor.value = false
  if (mode === 'save') {
    try {
      await apiFetch('/api/docker/compose/save', {
        method: 'POST',
        body: JSON.stringify({ dir, filename, content, mode: 'save' }),
      })
      await loadData()
    } catch (e) {
      errorMsg.value = e.message
    }
    return
  }

  composeOut.value = { open: true, title: `Compose ${mode} · ${dir}`, output: '', running: true }
  try {
    const csrf = await getCsrfHeader()
    const res = await fetch('/api/docker/compose/save', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({ dir, filename, content, mode }),
    })
    await readStreamResponse(res)
  } catch (e) {
    composeOut.value.output += `\n[error] ${e.message}\n`
  } finally {
    composeOut.value.running = false
    await loadData()
  }
}

async function runComposeAction(p, action) {
  if (action === 'down' && !(await confirmDialog({
    title: 'Shut down project?',
    message: `"${p.name}" will be stopped and its containers and networks removed (docker compose down).`,
    confirmText: 'Down',
    danger: true,
  }))) return
  composeOut.value = { open: true, title: `Compose ${action} · ${p.name}`, output: '', running: true }
  try {
    const csrf = await getCsrfHeader()
    const res = await fetch('/api/docker/compose/action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify({ dir: p.dir, filename: p.file, action }),
    })
    await readStreamResponse(res)
  } catch (e) {
    composeOut.value.output += `\n[error] ${e.message}\n`
  } finally {
    composeOut.value.running = false
    await loadData()
  }
}

async function saveDockerSettings(newRoot) {
  errorMsg.value = ''
  try {
    const data = await apiFetch('/api/docker/compose/settings', {
      method: 'PUT',
      body: JSON.stringify({
        defaultRoot: newRoot ?? defaultComposeRoot.value,
        dockerHost: dockerHostInput.value,
      }),
    })
    defaultComposeRoot.value = data.defaultRoot
    dockerHostInput.value = data.dockerHost
    notify('Settings saved')
    await loadData()
  } catch (e) {
    errorMsg.value = e.message
  }
}

function onDefaultRootPicked(path) {
  showDefaultRootPicker.value = false
  saveDockerSettings(path)
}

async function pullImage() {
  const ref = pullImageRef.value.trim()
  if (!ref) return
  pulling.value = true
  errorMsg.value = ''
  try {
    await apiFetch('/api/docker/images/pull', {
      method: 'POST',
      body: JSON.stringify({ image: ref }),
    })
    pullImageRef.value = ''
    showPullModal.value = false
    notify('Image pulled')
    await loadData()
  } catch (e) {
    errorMsg.value = e.message || 'Pull failed'
  } finally {
    pulling.value = false
  }
}

async function removeImage(img) {
  if (!(await confirmDialog({
    title: 'Delete image?',
    message: `"${img.repoTags[0]}" will be removed from this host.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/docker/images/${encodeURIComponent(img.id)}`, { method: 'DELETE' })
    await loadData()
  } catch (e) {
    errorMsg.value = e.message
  }
}

async function pruneImages() {
  showImagesMenu.value = false
  if (!(await confirmDialog({
    title: 'Prune dangling images?',
    message: 'All unused dangling (<none>) images will be removed.',
    confirmText: 'Prune',
    danger: true,
  }))) return
  try {
    await apiFetch('/api/docker/images/prune', { method: 'POST' })
    notify('Pruned unused images')
    await loadData()
  } catch (e) {
    errorMsg.value = e.message
  }
}

function switchTab(next) {
  tab.value = next
  query.value = ''
  showImagesMenu.value = false
}

watch(() => props.open, (val) => {
  if (val) {
    query.value = ''
    showImagesMenu.value = false
    loadData()
  }
})
</script>

<template>
  <div v-if="open" class="docker-backdrop" :class="{ maximized }" @click.self="emit('close')" @click="showImagesMenu = false">
    <div class="docker-window" :class="{ maximized }">
      <aside class="dw-sidebar">
        <div class="dw-brand">
          <span class="dw-brand-icon">🐳</span>
          <span>Docker</span>
        </div>

        <nav class="dw-nav">
          <button :class="{ active: tab === 'overview' }" @click="switchTab('overview')">Overview</button>
          <button :class="{ active: tab === 'compose' }" @click="switchTab('compose')">Compose</button>
          <button :class="{ active: tab === 'containers' }" @click="switchTab('containers')">Containers</button>
          <button :class="{ active: tab === 'images' }" @click="switchTab('images')">Images</button>
          <button :class="{ active: tab === 'network' }" @click="switchTab('network')">Network</button>
        </nav>

        <div class="dw-nav-bottom">
          <button :class="{ active: tab === 'settings' }" @click="switchTab('settings')">Settings</button>
        </div>
      </aside>

      <div class="dw-main">
        <!-- Unified Top Toolbar -->
        <header class="dw-head">
          <h2 class="dw-title">{{ tabTitle }}</h2>
          <div class="dw-right">
            <span v-if="statusMsg" class="msg-ok">{{ statusMsg }}</span>
            <span v-if="errorMsg" class="msg-err">{{ errorMsg }}</span>

            <input
              v-if="tab === 'compose' || tab === 'containers' || tab === 'images'"
              v-model="query"
              class="head-search"
              placeholder="Search..."
            />

            <button v-if="tab !== 'settings'" class="btn small" :disabled="loading" @click="loadData">
              {{ loading ? 'Loading...' : 'Refresh' }}
            </button>

            <button v-if="tab === 'compose'" class="btn primary small" @click="openNewCompose">
              + New Compose
            </button>

            <div v-if="tab === 'images'" class="img-actions" @click.stop>
              <button class="btn small" @click="showImagesMenu = !showImagesMenu">•••</button>
              <button class="btn primary small" @click="showPullModal = true">+ Add Image</button>
              <div v-if="showImagesMenu" class="pop-menu">
                <button @click="pruneImages">Prune Unused</button>
              </div>
            </div>

            <button
              class="icon-btn"
              :title="maximized ? 'Restore' : 'Maximize'"
              @click="maximized = !maximized"
            >
              <svg v-if="!maximized" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="15 3 21 3 21 9" />
                <polyline points="9 21 3 21 3 15" />
                <line x1="21" y1="3" x2="14" y2="10" />
                <line x1="3" y1="21" x2="10" y2="14" />
              </svg>
              <svg v-else viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="4 14 10 14 10 20" />
                <polyline points="20 10 14 10 14 4" />
                <line x1="14" y1="10" x2="21" y2="3" />
                <line x1="3" y1="21" x2="10" y2="14" />
              </svg>
            </button>
            <button class="icon-btn close-btn" title="Close" @click="emit('close')">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>
        </header>

        <div class="dw-body">
          <!-- OVERVIEW -->
          <div v-if="tab === 'overview'" class="ov-page">
            <div v-if="!overview.available && !loading" class="offline-box">
              <h3>Docker Engine Unavailable</h3>
              <p>{{ overview.error || 'Cannot connect to Docker daemon' }}</p>
              <button class="btn small" @click="switchTab('settings')">Configure Source in Settings</button>
            </div>
            <template v-else>
              <div class="stats-grid">
                <div class="stat-card">
                  <div class="stat-label">Running</div>
                  <div class="stat-val green">{{ overview.running || 0 }}</div>
                </div>
                <div class="stat-card">
                  <div class="stat-label">Stopped</div>
                  <div class="stat-val" :class="{ red: (overview.stopped || 0) > 0 }">{{ overview.stopped || 0 }}</div>
                </div>
                <div class="stat-card">
                  <div class="stat-label">Containers</div>
                  <div class="stat-val">{{ overview.containersTotal || 0 }}</div>
                </div>
                <div class="stat-card">
                  <div class="stat-label">Images</div>
                  <div class="stat-val">{{ overview.images || 0 }}</div>
                </div>
              </div>

              <div class="engine-bar">
                <span>Docker {{ overview.serverVersion }}</span>
                <span>{{ overview.operatingSystem }} ({{ overview.architecture }})</span>
                <span>{{ overview.ncpu }} CPU · {{ formatBytes(overview.memTotalBytes) }} RAM</span>
              </div>

              <div class="panel list-panel">
                <h3 class="panel-title">Stopped Containers ({{ stoppedList.length }})</h3>
                <div v-if="stoppedList.length" class="c-list">
                  <div v-for="c in stoppedList" :key="c.id" class="c-row">
                    <span class="state-dot" :class="c.state"></span>
                    <div class="c-meta">
                      <div class="c-title">
                        <span>{{ c.name }}</span>
                        <span v-if="c.composeProject" class="badge compose">Compose: {{ c.composeProject }}</span>
                        <span v-else class="badge">Standalone</span>
                      </div>
                      <div class="c-sub">{{ c.status }} · {{ c.image }}</div>
                    </div>
                    <button class="btn small act" @click="runContainerAction(c, 'start')">Start</button>
                    <button class="btn small act" @click="openLogs(c)">Logs</button>
                  </div>
                </div>
                <div v-else class="empty-ok">All containers are running.</div>
              </div>
            </template>
          </div>

          <!-- COMPOSE -->
          <div v-else-if="tab === 'compose'" class="ct-page">
            <div class="panel list-panel">
              <div class="c-list">
                <div v-for="p in filteredCompose" :key="p.name + p.dir" class="c-row">
                  <span class="state-dot" :class="p.status"></span>
                  <div class="c-meta">
                    <div class="c-title">
                      <span>{{ p.name }}</span>
                      <span class="badge">{{ p.running }}/{{ p.total }} running</span>
                    </div>
                    <div class="c-sub">{{ p.dir ? `${p.dir}/${p.file}` : 'External compose project' }}</div>
                  </div>

                  <template v-if="p.dir">
                    <button v-if="p.status !== 'running'" class="btn small act green" @click="runComposeAction(p, 'up')">Up</button>
                    <button v-else class="btn small act" @click="runComposeAction(p, 'stop')">Stop</button>
                    <button class="btn small act" @click="runComposeAction(p, 'restart')">Restart</button>
                    <button class="btn small act" @click="runComposeAction(p, 'pull')">Pull</button>
                    <button class="btn small act" @click="openEditCompose(p)">YAML</button>
                    <button class="btn small act" @click="openComposeTerminal(p)">Terminal</button>
                    <button class="btn small act danger" @click="runComposeAction(p, 'down')">Down</button>
                  </template>
                </div>
                <div v-if="!filteredCompose.length" class="empty-ok">
                  No compose stacks found.
                </div>
              </div>
            </div>
          </div>

          <!-- CONTAINERS -->
          <div v-else-if="tab === 'containers'" class="ct-page">
            <div class="panel list-panel">
              <div class="c-list">
                <div v-for="c in filteredContainers" :key="c.id" class="c-row">
                  <span class="state-dot" :class="c.state"></span>
                  <div class="c-meta">
                    <div class="c-title">
                      <span>{{ c.name }}</span>
                      <button
                        v-if="c.composeProject"
                        class="badge compose clickable"
                        @click="switchTab('compose')"
                      >Compose: {{ c.composeProject }}</button>
                      <span v-else class="badge">Standalone</span>
                    </div>
                    <div class="c-sub">
                      {{ c.image }}
                      <span v-if="c.ports?.length"> · {{ c.ports.join(', ') }}</span>
                    </div>
                  </div>

                  <button v-if="c.state !== 'running'" class="btn small act green" @click="runContainerAction(c, 'start')">Start</button>
                  <button v-else class="btn small act" @click="runContainerAction(c, 'stop')">Stop</button>
                  <button class="btn small act" @click="runContainerAction(c, 'restart')">Restart</button>
                  <button class="btn small act" @click="openLogs(c)">Logs</button>
                  <button class="btn small act" :disabled="c.state !== 'running'" @click="openTerminal(c)">Terminal</button>
                  <button class="btn small act danger del-btn" @click="runContainerAction(c, 'remove')"><svg class="ic" viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg><span>Delete</span></button>
                </div>
                <div v-if="!filteredContainers.length" class="empty-ok">No containers found.</div>
              </div>
            </div>
          </div>

          <!-- IMAGES -->
          <div v-else-if="tab === 'images'" class="ct-page">
            <div class="panel list-panel">
              <div class="c-list">
                <div v-for="img in filteredImages" :key="img.id" class="c-row">
                  <div class="c-meta">
                    <div class="c-title">
                      <span>{{ img.repoTags[0] }}</span>
                      <span v-if="img.containers > 0" class="badge compose">In Use</span>
                    </div>
                    <div class="c-sub">{{ img.shortID }} · {{ formatBytes(img.size) }}</div>
                  </div>
                  <button class="btn small act danger del-btn" @click="removeImage(img)"><svg class="ic" viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg><span>Delete</span></button>
                </div>
                <div v-if="!filteredImages.length" class="empty-ok">No local images.</div>
              </div>
            </div>
          </div>

          <!-- NETWORK -->
          <div v-else-if="tab === 'network'" class="net-page">
            <div class="panel list-panel">
              <h3 class="panel-title">Occupied Ports ({{ occupiedPorts.length }})</h3>
              <div class="c-list">
                <div v-for="(p, idx) in occupiedPorts" :key="idx" class="c-row">
                  <span class="state-dot" :class="p.state"></span>
                  <div class="c-meta">
                    <div class="c-title"><code>{{ p.mapping }}</code></div>
                    <div class="c-sub">{{ p.container }}</div>
                  </div>
                </div>
                <div v-if="!occupiedPorts.length" class="empty-ok">No published ports.</div>
              </div>
            </div>

            <div class="panel list-panel">
              <h3 class="panel-title">Docker Networks ({{ networks.length }})</h3>
              <div class="c-list">
                <div v-for="n in networks" :key="n.id" class="c-row">
                  <div class="c-meta">
                    <div class="c-title">
                      <span>{{ n.name }}</span>
                      <span class="badge">{{ n.driver }}</span>
                    </div>
                    <div class="c-sub">
                      {{ n.containers?.length ? n.containers.join(', ') : 'No attached containers' }}
                    </div>
                  </div>
                </div>
                <div v-if="!networks.length" class="empty-ok">No networks found.</div>
              </div>
            </div>
          </div>

          <!-- SETTINGS -->
          <div v-else-if="tab === 'settings'" class="settings-page">
            <div class="panel cfg-card">
              <h3>Docker Source</h3>
              <div class="row">
                <input v-model="dockerHostInput" class="text-in" placeholder="unix:///var/run/docker.sock" />
                <button class="btn primary" @click="saveDockerSettings()">Save</button>
              </div>
            </div>

            <div class="panel cfg-card">
              <h3>Default Compose Directory</h3>
              <p class="cfg-desc">Mounted stack roots: <code>{{ stackRoots.join(', ') }}</code></p>
              <div class="row">
                <input v-model="defaultComposeRoot" class="text-in" readonly />
                <button class="btn" @click="showDefaultRootPicker = true">Browse</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Add / Pull Image Modal -->
    <div v-if="showPullModal" class="sub-backdrop" @click.self="showPullModal = false">
      <form class="sub-modal" @submit.prevent="pullImage">
        <div class="sub-head">
          <h3>Pull Image</h3>
          <button type="button" class="close-x" @click="showPullModal = false">×</button>
        </div>
        <input
          v-model="pullImageRef"
          class="text-in"
          placeholder="e.g. nginx:latest or ghcr.io/user/app:latest"
          autofocus
          required
        />
        <div class="row end">
          <button type="button" class="btn" @click="showPullModal = false">Cancel</button>
          <button type="submit" class="btn primary" :disabled="pulling">
            {{ pulling ? 'Pulling...' : 'Pull' }}
          </button>
        </div>
      </form>
    </div>

    <LogDrawer :open="showLogs" :container="activeLogContainer" @close="showLogs = false" />
    <TerminalDrawer :open="showTerm" :container="activeTermContainer" @close="showTerm = false" />
    <ComposeEditorModal
      :open="showComposeEditor"
      :isNew="composeEditorIsNew"
      :defaultRoot="defaultComposeRoot"
      :initialDir="editingComposeDir"
      @close="showComposeEditor = false"
      @saved="handleComposeSaved"
    />
    <ComposeOutputDrawer
      :open="composeOut.open"
      :title="composeOut.title"
      :output="composeOut.output"
      :running="composeOut.running"
      @close="composeOut.open = false"
    />
    <FolderPickerModal
      :open="showDefaultRootPicker"
      :initialPath="defaultComposeRoot"
      @close="showDefaultRootPicker = false"
      @select="onDefaultRootPicked"
    />
  </div>
</template>

<style scoped>
.docker-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.docker-backdrop.maximized { padding: 0; }
.docker-window {
  width: min(1260px, 94vw);
  height: min(780px, 90vh);
  background: rgba(20, 25, 38, 0.94);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 22px;
  display: flex;
  overflow: hidden;
  color: #f3f6fc;
  transition: width 0.15s ease, height 0.15s ease, border-radius 0.15s ease;
}
.docker-window.maximized {
  width: 100vw;
  height: 100vh;
  border-radius: 0;
  border: none;
}
.dw-sidebar {
  width: 192px;
  flex-shrink: 0;
  background: rgba(12, 16, 26, 0.65);
  border-right: 1px solid rgba(255, 255, 255, 0.09);
  padding: 18px 12px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.dw-brand {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 0 8px;
  font-size: 15px;
  font-weight: 600;
}
.dw-brand-icon { font-size: 18px; }
.dw-nav, .dw-nav-bottom { display: flex; flex-direction: column; gap: 4px; }
.dw-nav-bottom {
  margin-top: auto;
  padding-top: 12px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
}
.dw-nav button, .dw-nav-bottom button {
  text-align: left;
  padding: 9px 12px;
  border-radius: 10px;
  border: 1px solid transparent;
  background: transparent;
  color: rgba(255, 255, 255, 0.72);
  cursor: pointer;
  font-size: 13px;
}
.dw-nav button:hover, .dw-nav-bottom button:hover { background: rgba(255, 255, 255, 0.06); }
.dw-nav button.active, .dw-nav-bottom button.active {
  background: rgba(59, 130, 246, 0.18);
  border-color: rgba(96, 165, 250, 0.35);
  color: #93c5fd;
  font-weight: 500;
}
.dw-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.dw-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 18px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  flex-shrink: 0;
  gap: 12px;
}
.dw-title { font-size: 15px; font-weight: 600; }
.dw-right { display: flex; align-items: center; gap: 8px; }
.head-search {
  width: 210px;
  padding: 6px 10px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 12px;
  outline: none;
}
.img-actions { position: relative; display: flex; align-items: center; gap: 6px; }
.pop-menu {
  position: absolute;
  top: 34px;
  right: 92px;
  background: rgba(22, 28, 42, 0.98);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 10px;
  padding: 4px;
  z-index: 20;
  min-width: 130px;
}
.pop-menu button {
  width: 100%;
  text-align: left;
  padding: 7px 10px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: #fecaca;
  font-size: 12px;
  cursor: pointer;
}
.pop-menu button:hover { background: rgba(239, 68, 68, 0.18); }

.msg-ok { color: #86efac; font-size: 12px; }
.msg-err { color: #fca5a5; font-size: 12px; max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: none;
  border: none;
  color: rgba(255, 255, 255, 0.72);
  cursor: pointer;
}
.icon-btn:hover {
  background: rgba(255, 255, 255, 0.08);
  color: #fff;
}
.close-x { background: none; border: none; color: #fff; font-size: 22px; cursor: pointer; line-height: 1; }
.dw-body { flex: 1; min-height: 0; padding: 16px 18px; display: flex; flex-direction: column; }
.offline-box { margin: auto; text-align: center; display: flex; flex-direction: column; align-items: center; gap: 10px; color: rgba(255, 255, 255, 0.72); }
.offline-box p { font-size: 12px; color: rgba(255, 255, 255, 0.48); }

.ov-page, .ct-page { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
.net-page { flex: 1; min-height: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.settings-page { display: flex; flex-direction: column; gap: 14px; max-width: 640px; }
.cfg-card { display: flex; flex-direction: column; gap: 8px; }
.cfg-card h3 { font-size: 14px; }
.cfg-desc { font-size: 12px; color: rgba(255, 255, 255, 0.58); }
.cfg-desc code { background: rgba(255, 255, 255, 0.1); padding: 1px 6px; border-radius: 5px; }

.stats-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; flex-shrink: 0; }
.stat-card {
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 14px;
  padding: 14px 16px;
}
.stat-label { font-size: 12px; color: rgba(255, 255, 255, 0.6); margin-bottom: 6px; }
.stat-val { font-size: 24px; font-weight: 600; }
.stat-val.green { color: #4ade80; }
.stat-val.red { color: #f87171; }
.engine-bar {
  display: flex;
  justify-content: space-between;
  padding: 10px 14px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid rgba(255, 255, 255, 0.07);
  font-size: 12px;
  color: rgba(255, 255, 255, 0.72);
  flex-shrink: 0;
}
.panel {
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 16px;
  padding: 14px;
}
.list-panel { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.panel-title { font-size: 13px; margin-bottom: 10px; color: rgba(255, 255, 255, 0.85); }
.row { display: flex; align-items: center; gap: 8px; }
.row.end { justify-content: flex-end; }
.text-in {
  flex: 1;
  width: 100%;
  padding: 8px 11px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 13px;
  outline: none;
}
.c-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 8px; }
.c-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.06);
}
.state-dot { width: 9px; height: 9px; border-radius: 50%; background: #64748b; flex-shrink: 0; }
.state-dot.running { background: #22c55e; }
.state-dot.exited, .state-dot.dead, .state-dot.stopped { background: #ef4444; }
.state-dot.restarting, .state-dot.paused, .state-dot.partial { background: #f59e0b; }
.c-meta { flex: 1; min-width: 0; }
.c-title { display: flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 500; }
.c-title code { font-size: 12px; }
.badge {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.09);
  color: rgba(255, 255, 255, 0.72);
  font-weight: 400;
  border: none;
}
.badge.compose {
  background: rgba(59, 130, 246, 0.2);
  border: 1px solid rgba(96, 165, 250, 0.35);
  color: #93c5fd;
}
.badge.clickable { cursor: pointer; }
.c-sub { font-size: 11px; color: rgba(255, 255, 255, 0.55); margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.btn {
  padding: 7px 12px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.btn:disabled { opacity: 0.4; cursor: default; }
.btn.small { padding: 5px 10px; }
.btn.act { min-width: 54px; text-align: center; }
.btn.primary { background: #3b82f6; border-color: #60a5fa; }
.btn.green { background: rgba(34, 197, 94, 0.2); border-color: rgba(34, 197, 94, 0.45); color: #bbf7d0; }
.btn.danger { background: rgba(239, 68, 68, 0.2); border-color: rgba(239, 68, 68, 0.45); color: #fecaca; }
.del-btn { display: inline-flex; align-items: center; justify-content: center; gap: 5px; }
.del-btn .ic { flex: none; }
.empty-ok { margin: auto; font-size: 13px; color: rgba(255, 255, 255, 0.55); }

.sub-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.sub-modal {
  width: min(440px, 95vw);
  background: rgba(20, 25, 38, 0.97);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 18px;
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  color: #f3f6fc;
}
.sub-head { display: flex; justify-content: space-between; align-items: center; }
.sub-head h3 { font-size: 15px; }
</style>
