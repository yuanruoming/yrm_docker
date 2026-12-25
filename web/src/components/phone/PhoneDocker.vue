<script setup>
// Docker on the phone: the list pages, with project and container pages on top.
import { computed, nextTick, ref, watch } from 'vue'
import { portUrl } from '../../lib/serverAddress'
import { isDatabasePort } from '../../lib/webPort'
import ActionMenu from '../ActionMenu.vue'
import BackupsPage from '../docker/BackupsPage.vue'
import Icon from '../Icon.vue'
import PhoneContainer from './PhoneContainer.vue'
import PhoneOverview from './PhoneOverview.vue'
import PhoneProject from './PhoneProject.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneScreen from './PhoneScreen.vue'
import RunButton from './RunButton.vue'
import { useEscape } from '../../lib/escape'
import { issueText, summarize } from '../../lib/health'
import { openContextMenu } from '../../lib/menu'
import { busy, projectRow, toggleContainer, toggleProject } from './run'
import {
  allRunning, checkImageUpdates, composeContextMenu, composeProjects, containerContextMenu, containers, containerStatus,
  formatBytes, imageCheck, imageMenu, images, isSelf, loadData, loaded, loading, networkMenu, networks, occupiedPorts,
  openCleanup, openContainer, openNewCompose, openNewNetwork, openProject, overview, projectKey, pruneImages, pullDialog,
  timeAgo, view,
} from '../docker/useDocker'

const props = defineProps({ active: Boolean })
const page = defineModel('page', { type: String, required: true })
const emit = defineEmits(['back'])

const PAGES = [
  { key: 'overview', label: 'Overview', icon: 'overview' },
  { key: 'compose', label: 'Compose', icon: 'compose' },
  { key: 'containers', label: 'Containers', icon: 'containers' },
  { key: 'images', label: 'Images', icon: 'images' },
  { key: 'network', label: 'Network', icon: 'network' },
  { key: 'backup', label: 'Backup', icon: 'archive' },
]
const title = computed(() => PAGES.find((p) => p.key === page.value).label)
const pageMenu = computed(() => PAGES.map((p) => ({
  label: p.label, icon: p.icon, checked: p.key === page.value, action: () => { page.value = p.key },
})))

// ---- Search ----
const searching = ref(false)
const query = ref('')
const searchRef = ref(null)
async function openSearch() {
  searching.value = true
  await nextTick()
  searchRef.value?.focus()
}
function closeSearch() {
  searching.value = false
  query.value = ''
}
watch(page, closeSearch)

const has = (...texts) => {
  const q = query.value.trim().toLowerCase()
  return !q || texts.some((t) => String(t || '').toLowerCase().includes(q))
}
const projectList = computed(() => composeProjects.value.filter((p) => has(p.name, p.dir)))
const containerList = computed(() => containers.value.filter((c) => has(c.name, c.image, c.composeProject)))
const imageList = computed(() => images.value.filter((i) => has(i.shortId, ...i.repoTags)))
const networkList = computed(() => networks.value.filter((n) => has(n.name, n.subnet, ...n.containers.map((c) => c.name))))
const portList = computed(() => occupiedPorts.value.filter((p) => has(p.hostPort, p.container, p.project)))

// Back leaves the search first, then the detail page, then Docker.
useEscape(() => props.active, () => {
  if (searching.value && !view.value) closeSearch()
  else emit('back')
}, { page: true })

// ---- Rows ----
function containerRow(c) {
  const issue = summarize([c]).issues[0]
  return { title: c.name, dot: issue ? 'bad' : containerStatus(c).cls, sub: issue ? issueText(issue) : c.status, bad: !!issue }
}

function imageRow(i) {
  const parts = [formatBytes(i.size)]
  if (!i.containers) parts.push('Unused')
  if (i.update === 'failed') parts.push('Check failed')
  if (i.update === 'local') parts.push('Built locally')
  return { title: i.repoTags[0], sub: parts.join(' · '), note: i.update === 'available' ? 'Update available' : '' }
}
const imagesMenu = computed(() => [
  { label: 'Check for Updates', icon: 'update', disabled: imageCheck.checking, action: checkImageUpdates },
  { label: 'Prune Dangling Images', icon: 'trash', action: pruneImages },
  { label: 'Clean Up Disk…', icon: 'broom', action: openCleanup },
])
const checkedText = computed(() => {
  if (imageCheck.checking) return 'Checking for updates…'
  return imageCheck.lastChecked ? `Last checked ${timeAgo(imageCheck.lastChecked)}` : 'Not checked for updates yet'
})
function openPull() {
  pullDialog.error = ''
  pullDialog.open = true
}

const expanded = ref('') // network that shows its containers
function networkSub(n) {
  const count = n.containers.length
  return [n.subnet, `${count} container${count === 1 ? '' : 's'}`].filter(Boolean).join(' · ')
}
const isDb = (p) => p.protocol === 'tcp' && isDatabasePort(p.containerPort)
const portHref = (p) => (p.protocol === 'tcp' && !isDb(p) ? portUrl(p.hostPort) : '')

// ---- Detail pages ----
const project = computed(() => (view.value?.kind === 'project' && composeProjects.value.find((p) => projectKey(p) === view.value.key)) || null)
const container = computed(() => (view.value?.kind === 'container' && containers.value.find((c) => c.id === view.value.id)) || null)
</script>

<template>
  <div>
    <!-- Only hidden behind a detail page, so the list keeps its place. -->
    <PhoneScreen v-show="!view" :title="title" :menu="pageMenu">
      <template #actions>
        <template v-if="overview.available">
          <button v-if="page !== 'overview' && page !== 'backup'" class="ps-btn" aria-label="Search" @click="searching ? closeSearch() : openSearch()"><Icon :name="searching ? 'x' : 'search'" :size="20" /></button>
          <ActionMenu v-if="page === 'images'" :items="imagesMenu" />
          <button v-if="page === 'compose'" class="ps-btn" aria-label="New Compose" @click="openNewCompose"><Icon name="plus" :size="22" /></button>
          <button v-if="page === 'images'" class="ps-btn" aria-label="Add Image" @click="openPull"><Icon name="plus" :size="22" /></button>
          <button v-if="page === 'network'" class="ps-btn" aria-label="New Network" @click="openNewNetwork"><Icon name="plus" :size="22" /></button>
        </template>
      </template>
      <template #top>
        <input
          v-if="searching"
          ref="searchRef"
          v-model="query"
          class="text-in ps-search"
          enterkeyhint="search"
          placeholder="Search…"
          spellcheck="false"
          autocomplete="off"
          @keydown.enter="searchRef.blur()"
        />
      </template>

      <div v-if="!loaded" class="pu-empty">Loading…</div>
      <div v-else-if="!overview.available" class="pu-empty">
        {{ overview.error || 'Cannot connect to Docker.' }}
        <button class="pu-wide" :disabled="loading" @click="loadData()">Try Again</button>
      </div>

      <PhoneOverview v-else-if="page === 'overview'" :active="active && !view" />

      <div v-else-if="page === 'compose'" class="pu-list">
        <PhoneRow v-for="p in projectList" :key="projectKey(p)" v-bind="projectRow(p)" class="tap" @click="openProject(p)" @contextmenu="composeContextMenu($event, p)">
          <RunButton v-if="!p.self" :on="allRunning(p)" :busy="busy[projectKey(p)]" @click.stop="toggleProject(p)" />
        </PhoneRow>
        <div v-if="!projectList.length" class="pu-empty">No projects found.</div>
      </div>

      <div v-else-if="page === 'containers'" class="pu-list">
        <PhoneRow v-for="c in containerList" :key="c.id" v-bind="containerRow(c)" class="tap" @click="openContainer(c)" @contextmenu="containerContextMenu($event, c)">
          <RunButton v-if="!isSelf(c)" :on="c.state === 'running'" :busy="busy[c.id]" @click.stop="toggleContainer(c)" />
        </PhoneRow>
        <div v-if="!containerList.length" class="pu-empty">No containers found.</div>
      </div>

      <template v-else-if="page === 'images'">
        <div class="pu-group"><span>{{ checkedText }}</span></div>
        <div class="pu-list">
          <PhoneRow v-for="i in imageList" :key="i.id" v-bind="imageRow(i)" @contextmenu="openContextMenu($event, imageMenu(i))">
            <ActionMenu :items="imageMenu(i)" />
          </PhoneRow>
          <div v-if="!imageList.length" class="pu-empty">No images found.</div>
        </div>
      </template>

      <BackupsPage v-else-if="page === 'backup'" :active="active && !view" />

      <template v-else>
        <div class="pu-list">
          <template v-for="n in networkList" :key="n.id">
            <PhoneRow :title="n.name" :sub="networkSub(n)" class="tap" @click="expanded = expanded === n.id ? '' : n.id" @contextmenu="openContextMenu($event, networkMenu(n))">
              <ActionMenu v-if="!n.system" :items="networkMenu(n)" />
            </PhoneRow>
            <div v-if="expanded === n.id" class="pd-members">
              <div v-for="c in n.containers" :key="c.id"><i class="pu-dot" :class="{ running: c.state === 'running' }"></i><span>{{ c.name }}</span><em>{{ c.ip }}</em></div>
              <div v-if="!n.containers.length">No containers attached.</div>
            </div>
          </template>
          <div v-if="!networkList.length" class="pu-empty">No networks found.</div>
        </div>
        <template v-if="portList.length">
          <div class="pu-group"><span>Ports in use</span></div>
          <div class="pu-list">
            <PhoneRow
              v-for="(p, i) in portList"
              :key="i"
              :title="String(p.hostPort)"
              :sub="`${p.container} · ${p.containerPort}/${p.protocol}`"
              :dot="p.state === 'running' ? 'running' : ''"
              :href="portHref(p)"
              :db="isDb(p)"
            />
          </div>
        </template>
      </template>
    </PhoneScreen>

    <PhoneProject v-if="project" :key="view.key" :project="project" :active="active" @back="emit('back')" />
    <PhoneContainer v-else-if="container" :key="view.id" :container="container" :active="active" @back="emit('back')" />
    <PhoneScreen v-else-if="view" title="" back @back="emit('back')">
      <div class="pu-empty">{{ loaded ? 'Not found. It may have been removed or recreated.' : 'Loading…' }}</div>
    </PhoneScreen>
  </div>
</template>

<style scoped>
.pd-members { padding: 2px 16px 12px; font-size: 13.5px; color: var(--c-text-2); }
.pd-members div { display: flex; align-items: center; gap: 10px; min-height: 32px; }
.pd-members span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pd-members em { font-style: normal; color: var(--c-text-3); }
</style>
