<script setup>
// Add / Edit App. The home page reloads by itself after a change (appsChanged).
import { computed, reactive, ref } from 'vue'
import AppIcon from '../AppIcon.vue'
import BaseModal from '../BaseModal.vue'
import CategoryDialog from './CategoryDialog.vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { completeUrl } from '../../lib/appUrl'
import { needsHttps } from '../../lib/builtInWindow'
import { categories, sortedCategories } from '../../lib/categories'
import { appsChanged, deleteApp, fillIcon, lookupIcon, prettyName } from '../../lib/homeApps'
import { openMenuForAnchor } from '../../lib/menu'
import { isPhone } from '../../lib/phone'
import { toast } from '../../lib/toast'

const open = ref(false)
const editing = ref(null) // the app being edited, null for a new one
const fetchingIcon = ref(false)
const pageUrl = window.location.href
const appForm = reactive({
  name: '',
  url: '',
  icon: '',
  categoryId: null,
  pinned: true,
  builtInWindow: false,
  dockerContainer: '',
})

const categoryDialog = ref(null)
const categoryName = computed(() => categories.value.find((c) => c.id === appForm.categoryId)?.name || '')
function openCategoryMenu(ev) {
  const item = (id, label) => ({
    label,
    icon: id === (categoryName.value ? appForm.categoryId : null) ? 'check' : undefined,
    action: () => { appForm.categoryId = id },
  })
  openMenuForAnchor(ev.currentTarget, [
    { label: 'New Category…', icon: 'plus', always: true, action: newCategory },
    { sep: true },
    item(null, 'None'),
    ...sortedCategories(categories.value).map((c) => item(c.id, c.name)),
  ], { search: categories.value.length > 8, placeholder: 'Search categories…', empty: 'No matching categories' })
}
async function newCategory() {
  const c = await categoryDialog.value.create()
  if (!c) return
  if (!categories.value.some((x) => x.id === c.id)) categories.value.push(c) // before the reload brings it
  appForm.categoryId = c.id
}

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
  appForm.url = completeUrl(appForm.url)
  const { url } = appForm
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

// Errors stay in the dialog.
const appError = ref('')

function add() {
  appError.value = ''
  editing.value = null
  Object.assign(appForm, {
    name: '',
    url: '',
    icon: '',
    categoryId: null,
    pinned: true,
    builtInWindow: false,
    dockerContainer: '',
  })
  lastAutoUrl = ''
  containerAuto.value = false
  open.value = true
  loadContainerOptions()
}

function edit(app) {
  appError.value = ''
  editing.value = app
  Object.assign(appForm, {
    name: app.name,
    url: app.url,
    icon: app.icon || '',
    categoryId: app.categoryId || null,
    pinned: !!app.pinned,
    builtInWindow: !!app.builtInWindow,
    dockerContainer: app.dockerContainer || '',
  })
  lastAutoUrl = app.url
  containerAuto.value = false
  open.value = true
  loadContainerOptions()
}

async function fetchFavicon() {
  appForm.url = completeUrl(appForm.url)
  if (!appForm.url) return
  fetchingIcon.value = true
  appError.value = ''
  try {
    const c = linkedOption.value
    const data = await apiFetch('/api/icons/fetch', {
      method: 'POST',
      body: JSON.stringify({ url: appForm.url, name: appForm.name || c?.service || '', image: c?.image || '', container: appForm.dockerContainer }),
    })
    appForm.icon = data.icon
    if (!appForm.name && data.title) appForm.name = data.title
    toast.success(data.source === 'library' ? 'Icon found in the icon library' : 'Icon fetched')
  } catch (e) {
    appError.value = e.message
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
    toast.success('Icon uploaded')
  } catch (e) {
    appError.value = e.message
  } finally {
    ev.target.value = ''
  }
}

async function saveApp() {
  appForm.url = completeUrl(appForm.url)
  const payload = {
    name: appForm.name.trim(),
    url: appForm.url,
    icon: appForm.icon.trim() || '🌐',
    categoryId: categoryName.value ? appForm.categoryId : null,
    pinned: appForm.pinned,
    builtInWindow: appForm.builtInWindow,
    dockerContainer: appForm.dockerContainer.trim(),
  }
  appError.value = ''
  try {
    let saved
    if (editing.value) {
      saved = await apiFetch(`/api/apps/${editing.value.id}`, { method: 'PUT', body: JSON.stringify(payload) })
      toast.success('Saved')
    } else {
      saved = await apiFetch('/api/apps', { method: 'POST', body: JSON.stringify(payload) })
      toast.success('Added')
    }
    open.value = false
    appsChanged.value++
    fillIcon(saved)
  } catch (e) {
    appError.value = e.message
  }
}

async function remove() {
  if (await deleteApp(editing.value)) open.value = false
}

defineExpose({ add, edit })
</script>

<template>
  <BaseModal :open="open" :title="editing ? 'Edit App' : 'Add App'" :width="460" form :error="appError" @close="open = false" @submit="saveApp">
    <label class="field">
      <span>URL</span>
      <div class="row">
        <input v-model="appForm.url" class="text-in" placeholder="https://..." required @blur="autoFill" @paste="onUrlPaste" />
        <button type="button" class="btn" :class="{ busy: fetchingIcon }" :disabled="fetchingIcon || !appForm.url" @click="fetchFavicon">Fetch Icon</button>
      </div>
    </label>
    <div class="two">
      <label class="field">
        <span>Name</span>
        <input v-model="appForm.name" class="text-in" placeholder="My App" required />
      </label>
      <div class="field">
        <span>Category</span>
        <button type="button" class="text-in cat-btn" @click="openCategoryMenu">
          <span :class="{ none: !categoryName }">{{ categoryName || 'None' }}</span><Icon name="chevron" :size="14" />
        </button>
      </div>
    </div>
    <div class="field">
      <span>Icon <em>(emoji or image URL)</em></span>
      <div class="row">
        <div class="icon-prev">
          <AppIcon :icon="appForm.icon" :name="appForm.name" :size="38" />
          <span v-if="fetchingIcon" class="icon-spin"></span>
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
    <!-- A phone has no Dock and always opens a new tab. -->
    <template v-if="!isPhone">
      <div class="field">
        <span>Open in <em v-if="appForm.builtInWindow && needsHttps({ url: completeUrl(appForm.url) }, pageUrl)">(opens a new tab: the app needs https:// too)</em></span>
        <div class="seg">
          <button type="button" :class="{ on: !appForm.builtInWindow }" @click="appForm.builtInWindow = false">New tab</button>
          <button type="button" :class="{ on: appForm.builtInWindow }" @click="appForm.builtInWindow = true">Built-in window</button>
        </div>
      </div>
      <label class="check pin"><input type="checkbox" v-model="appForm.pinned" /> Pin to Dock</label>
    </template>
    <template #footer>
      <button v-if="isPhone && editing" type="button" class="btn danger" @click="remove">Delete</button>
      <button type="button" class="btn" @click="open = false">Cancel</button>
      <button type="submit" class="btn primary">{{ editing ? 'Save' : 'Add App' }}</button>
    </template>
  </BaseModal>
  <CategoryDialog ref="categoryDialog" />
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
.row { display: flex; gap: 8px; align-items: center; }
.two { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 10px; }
.cat-btn { display: flex; align-items: center; justify-content: space-between; gap: 8px; text-align: left; cursor: pointer; }
.cat-btn span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cat-btn .none { color: var(--c-text-3); }
.pin { align-self: flex-start; padding-top: 2px; }
</style>
