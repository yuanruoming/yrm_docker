<script setup>
// Docker window: sidebar pages, plus project / container detail views.
// State and actions live in docker/useDocker.js; each page is its own component.
import { computed, ref, watch } from 'vue'
import WindowShell from './WindowShell.vue'
import ActionMenu from './ActionMenu.vue'
import Icon from './Icon.vue'
import OverviewPage from './docker/OverviewPage.vue'
import ComposePage from './docker/ComposePage.vue'
import ContainersPage from './docker/ContainersPage.vue'
import ImagesPage from './docker/ImagesPage.vue'
import NetworkPage from './docker/NetworkPage.vue'
import ProjectDetail from './docker/ProjectDetail.vue'
import ContainerDetail from './docker/ContainerDetail.vue'
import DockerDialogs from './docker/DockerDialogs.vue'
import './docker/docker.css'
import { useLiveStats } from './docker/liveStats'
import { isPhone } from '../lib/phone'
import {
  loading, loadData, composeProjects, containers, projectKey, useDockerData,
  view, closeDetail, openProject, openNewCompose, openNewNetwork, pullDialog, pruneImages, openCleanup, imageCheck, checkImageUpdates,
} from './docker/useDocker'

const props = defineProps({ open: Boolean })
const emit = defineEmits(['close'])

// Live usage starts with the window (not with the Overview page), so the numbers are
// usually there before the page is looked at; it stops a few seconds after closing.
useLiveStats(() => props.open)
useDockerData(() => props.open)

const NAV = [
  { key: 'overview', label: 'Overview', icon: 'overview' },
  { key: 'compose', label: 'Compose', icon: 'compose' },
  { key: 'containers', label: 'Containers', icon: 'containers' },
  { key: 'images', label: 'Images', icon: 'images' },
  { key: 'network', label: 'Network', icon: 'network' },
]

const tab = ref('overview')
const query = ref('')
const netSub = ref('networks')

const tabTitle = computed(() => NAV.find((n) => n.key === tab.value)?.label || '')
const searchable = computed(() => ['compose', 'containers', 'images', 'network'].includes(tab.value))

async function switchTab(next) {
  if (!(await closeDetail()) || !next) return
  tab.value = next
  query.value = ''
}

// ---- Detail views (inside the window, with a breadcrumb back to the list) ----
const detailProject = computed(() => {
  if (view.value?.kind !== 'project') return null
  return composeProjects.value.find((p) => projectKey(p) === view.value.key) || null
})

const detailContainer = computed(() => {
  if (view.value?.kind !== 'container') return null
  return containers.value.find((c) => c.id === view.value.id) || null
})

const inDetail = computed(() => !!view.value)
const detailMissing = computed(() => inDetail.value && !loading.value && !detailProject.value && !detailContainer.value)

const detailName = computed(() => detailProject.value?.name || detailContainer.value?.name || '')

// Phone: a project opened from the Home page leads back there.
const fromHome = ref(false)
watch(view, (v) => { if (!v) fromHome.value = false })
async function leaveDetail() {
  const home = fromHome.value
  if (await closeDetail() && home) emit('close')
}
async function openFromHome(p) {
  await openProject(p)
  fromHome.value = true
}

// Esc inside a detail view goes back to the page it was opened from; otherwise it closes.
function onEscape() {
  if (inDetail.value) leaveDetail()
  else emit('close')
}

const imagesHeaderMenu = computed(() => [
  isPhone.value && { label: 'Check for Updates', icon: 'update', disabled: imageCheck.checking, action: checkImageUpdates },
  { label: 'Prune Dangling Images', icon: 'trash', action: pruneImages },
  { label: 'Clean Up Disk…', icon: 'broom', action: openCleanup },
])

function openPull() {
  pullDialog.error = ''
  pullDialog.open = true
}

// The window is only hidden when closed, so tab / search / detail survive.
defineExpose({ goTo: switchTab, openFromHome })

// Refresh: icon spins at least one turn, the button keeps its size.
const spinning = ref(false)
async function refresh() {
  if (spinning.value) return
  spinning.value = true
  const minTurn = new Promise((r) => setTimeout(r, 700))
  await Promise.all([loadData(), minTurn])
  spinning.value = false
}
</script>

<template>
  <WindowShell
    :open="open"
    logo="docker"
    title="Docker"
    :nav="NAV"
    :active="tab"
    :escape="onEscape"
    :heading="tabTitle"
    :focused="inDetail"
    @select="switchTab"
    @close="emit('close')"
  >
    <template #heading>
      <template v-if="inDetail">
        <button class="crumb" @click="leaveDetail"><Icon v-if="isPhone" name="chevron" :size="18" />{{ fromHome ? 'Home' : tabTitle }}</button>
        <Icon name="chevron" :size="14" class="crumb-sep" />
        <span class="crumb-cur">{{ detailName }}</span>
      </template>
      <template v-else>{{ tabTitle }}</template>
    </template>

    <template #actions>
      <input v-if="searchable && !inDetail" v-model="query" class="text-in head-search" placeholder="Search..." />
      <button class="icon-btn refresh-btn" :class="{ spinning }" :disabled="spinning" @click="refresh">
        <Icon name="restart" :size="15" />
      </button>
      <template v-if="!inDetail">
        <button v-if="tab === 'compose'" class="btn primary small" @click="openNewCompose"><Icon name="plus" :size="13" /><span>New Compose</span></button>
        <button v-if="tab === 'network' && netSub === 'networks'" class="btn primary small" @click="openNewNetwork"><Icon name="plus" :size="13" /><span>New Network</span></button>
        <template v-if="tab === 'images'">
          <button v-if="!isPhone" class="btn small check-btn" :disabled="imageCheck.checking" @click="checkImageUpdates">
            <span v-if="imageCheck.checking" class="btn-spin"></span><Icon v-else name="update" :size="13" /><span>Check for Updates</span>
          </button>
          <ActionMenu :items="imagesHeaderMenu" />
          <button class="btn primary small" @click="openPull"><Icon name="plus" :size="13" /><span>Add Image</span></button>
        </template>
      </template>
    </template>

    <div class="dk">
      <template v-if="inDetail">
        <ProjectDetail v-if="detailProject" :key="view.key" :project="detailProject" :active="open" />
        <ContainerDetail v-else-if="detailContainer" :key="view.id" :container="detailContainer" :active="open" />
        <div v-else-if="detailMissing" class="offline-box">
          <h3>Not found</h3>
          <p>It may have been removed or recreated.</p>
          <button class="btn small" @click="closeDetail">Back to {{ tabTitle }}</button>
        </div>
      </template>
      <template v-else>
        <OverviewPage v-if="tab === 'overview'" :active="open" @go="switchTab" />
        <ComposePage v-else-if="tab === 'compose'" :query="query" />
        <ContainersPage v-else-if="tab === 'containers'" :query="query" />
        <ImagesPage v-else-if="tab === 'images'" :query="query" />
        <NetworkPage v-else-if="tab === 'network'" v-model:sub="netSub" :query="query" />
      </template>
    </div>
  </WindowShell>

  <DockerDialogs />
</template>

<style scoped>
.dk { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.refresh-btn { width: 30px; height: 30px; }
/* Same size whether idle or checking: only the icon turns into a spinner. */
.check-btn:disabled { opacity: 1; cursor: default; }
.btn-spin {
  width: 13px;
  height: 13px;
  flex: none;
  border-radius: 50%;
  border: 2px solid rgba(255, 255, 255, 0.25);
  border-top-color: #fff;
  animation: refresh-spin 0.8s linear infinite;
}
.refresh-btn:disabled { opacity: 0.55; cursor: default; }
.refresh-btn.spinning :deep(svg) { animation: refresh-spin 0.7s linear; }
@keyframes refresh-spin { to { transform: rotate(360deg); } }
.head-search { width: 210px; padding: 6px 10px; font-size: 12px; }
.crumb {
  border: none;
  background: none;
  padding: 2px 4px;
  margin-left: -4px;
  border-radius: 6px;
  color: var(--c-text-2);
  font: inherit;
  cursor: pointer;
}
.crumb:hover { color: #fff; background: var(--c-hover); }
.crumb-sep { transform: rotate(-90deg); color: var(--c-text-3); }
.phone .head-search { order: 1; flex: 0 0 100%; padding: 9px 12px; }
.phone .refresh-btn { width: 38px; height: 38px; }
.phone .crumb { display: flex; align-items: center; gap: 4px; padding: 8px 10px 8px 0; }
.phone .crumb :deep(.ico) { transform: rotate(90deg); }
.phone .crumb-sep, .phone .crumb-cur { display: none; }
.crumb-cur { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
