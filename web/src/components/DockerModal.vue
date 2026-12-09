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
import DockerSettingsPage from './docker/DockerSettingsPage.vue'
import ProjectDetail from './docker/ProjectDetail.vue'
import ContainerDetail from './docker/ContainerDetail.vue'
import DockerDialogs from './docker/DockerDialogs.vue'
import './docker/docker.css'
import {
  loading, loadData, composeProjects, containers, projectKey,
  view, closeDetail, openNewCompose, openNewNetwork, pullDialog, pruneImages, openCleanup,
} from './docker/useDocker'

const props = defineProps({ open: Boolean })
const emit = defineEmits(['close'])

const NAV = [
  { key: 'overview', label: 'Overview', icon: 'overview' },
  { key: 'compose', label: 'Compose', icon: 'compose' },
  { key: 'containers', label: 'Containers', icon: 'containers' },
  { key: 'images', label: 'Images', icon: 'images' },
  { key: 'network', label: 'Network', icon: 'network' },
]
const NAV_BOTTOM = [{ key: 'settings', label: 'Settings', icon: 'settings' }]

const tab = ref('overview')
const query = ref('')
const netSub = ref('networks')

const tabTitle = computed(() => [...NAV, ...NAV_BOTTOM].find((n) => n.key === tab.value)?.label || '')
const searchable = computed(() => ['compose', 'containers', 'images', 'network'].includes(tab.value))

async function switchTab(next) {
  if (!(await closeDetail())) return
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

// Esc inside a detail view goes back to the page it was opened from; otherwise it closes.
function onEscape() {
  if (inDetail.value) closeDetail()
  else emit('close')
}

const imagesHeaderMenu = [
  { label: 'Prune Dangling Images', icon: 'trash', action: pruneImages },
  { label: 'Clean Up Disk…', icon: 'broom', action: openCleanup },
]

function openPull() {
  pullDialog.open = true
}

// The window is only hidden when closed, so tab / search / detail survive.
watch(() => props.open, (val) => {
  if (val) loadData()
})
</script>

<template>
  <WindowShell
    :open="open"
    logo="docker"
    title="Docker"
    :nav="NAV"
    :nav-bottom="NAV_BOTTOM"
    :active="tab"
    :escape="onEscape"
    :heading="tabTitle"
    @select="switchTab"
    @close="emit('close')"
  >
    <template #heading>
      <template v-if="inDetail">
        <button class="crumb" @click="closeDetail">{{ tabTitle }}</button>
        <Icon name="chevron" :size="14" class="crumb-sep" />
        <span class="crumb-cur">{{ detailName }}</span>
      </template>
      <template v-else>{{ tabTitle }}</template>
    </template>

    <template #actions>
      <input v-if="searchable && !inDetail" v-model="query" class="text-in head-search" placeholder="Search..." />
      <button v-if="tab !== 'settings'" class="btn small" :disabled="loading" @click="loadData">
        {{ loading ? 'Loading...' : 'Refresh' }}
      </button>
      <template v-if="!inDetail">
        <button v-if="tab === 'compose'" class="btn primary small" @click="openNewCompose"><Icon name="plus" :size="13" /><span>New Compose</span></button>
        <button v-if="tab === 'network' && netSub === 'networks'" class="btn primary small" @click="openNewNetwork"><Icon name="plus" :size="13" /><span>New Network</span></button>
        <template v-if="tab === 'images'">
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
        <DockerSettingsPage v-else-if="tab === 'settings'" />
      </template>
    </div>
  </WindowShell>

  <DockerDialogs />
</template>

<style scoped>
.dk { flex: 1; min-height: 0; display: flex; flex-direction: column; }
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
.crumb-cur { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
