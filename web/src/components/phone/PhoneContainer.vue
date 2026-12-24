<script setup>
// One container on the phone. Terminal and logs are pages of their own.
import { computed } from 'vue'
import ActionMenu from '../ActionMenu.vue'
import LogViewer from '../docker/LogViewer.vue'
import TerminalView from '../docker/TerminalView.vue'
import ActionGrid from './ActionGrid.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneScreen from './PhoneScreen.vue'
import { issueText, summarize } from '../../lib/health'
import { statsById } from '../docker/liveStats'
import { useContainerInfo } from '../docker/useContainerInfo'
import { busy, toggleContainer } from './run'
import {
  composeProjects, containerMenu, containerStatus, formatMem, isSelf, openContainer, openProject, runContainerAction, view,
} from '../docker/useDocker'

const props = defineProps({ container: { type: Object, required: true }, active: Boolean })
const emit = defineEmits(['back'])

const tab = computed(() => view.value?.tab || 'info')
const { c, portRows, details } = useContainerInfo(() => props.container, () => props.active && tab.value === 'info')

const running = computed(() => c.value.state === 'running')
const issue = computed(() => summarize([c.value]).issues[0])
const summary = computed(() => {
  if (issue.value) return issueText(issue.value)
  const st = running.value && statsById.value[c.value.id]
  return [c.value.status, st && `CPU ${st.cpuPercent.toFixed(1)}%`, st && formatMem(st.memUsage)].filter(Boolean).join(' · ')
})
const project = computed(() => composeProjects.value.find((p) => p.name.toLowerCase() === (c.value.composeProject || '').toLowerCase()))

const actions = computed(() => {
  const on = running.value
  const list = [
    { label: 'Terminal', icon: 'terminal', disabled: !on, action: () => openContainer(c.value, 'terminal') },
    { label: 'Logs', icon: 'logs', action: () => openContainer(c.value, 'logs') },
  ]
  if (isSelf(c.value)) return list
  return [
    { label: on ? 'Stop' : 'Start', icon: on ? 'stop' : 'play', tone: on ? 'stop' : 'start', busy: busy[c.value.id], action: () => toggleContainer(c.value) },
    { label: 'Restart', icon: 'restart', disabled: !on, action: () => runContainerAction(c.value, 'restart') },
    ...list,
  ]
})
const logSources = computed(() => [{ id: c.value.id, label: c.value.composeService || c.value.name }])
</script>

<template>
  <PhoneScreen v-if="tab === 'info'" :title="c.name" back @back="emit('back')">
    <template #actions><ActionMenu v-if="!isSelf(c)" :items="containerMenu(c)" /></template>

    <p class="pc-state" :class="{ bad: issue }"><i class="pu-dot" :class="issue ? 'bad' : containerStatus(c).cls"></i>{{ summary }}</p>
    <ActionGrid :items="actions" />

    <div class="pu-group"><span>Details</span></div>
    <div class="pu-list">
      <PhoneRow v-if="project" title="Project" :value="project.name" go @click="openProject(project)" />
      <PhoneRow title="Image" :value="c.image" />
      <PhoneRow title="Created" :value="details.created" />
      <PhoneRow title="Restart" :value="details.restart" />
    </div>

    <template v-if="portRows.length">
      <div class="pu-group"><span>Ports</span></div>
      <div class="pu-list">
        <PhoneRow v-for="r in portRows" :key="r.key" :title="r.host === '—' ? 'Not published' : r.host" :sub="`Container ${r.container}/${r.proto}`" :href="r.href" :db="r.db" />
      </div>
    </template>

    <template v-if="details.nets.length">
      <div class="pu-group"><span>Networks</span></div>
      <div class="pu-list"><PhoneRow v-for="n in details.nets" :key="n.name" :title="n.name" :value="n.ip || '—'" /></div>
    </template>

    <template v-if="details.mounts.length">
      <div class="pu-group"><span>Storage</span></div>
      <div class="pu-list"><PhoneRow v-for="m in details.mounts" :key="m.dest" :title="m.source" :sub="`${m.dest}${m.ro ? ' · read-only' : ''}`" wrap /></div>
    </template>
  </PhoneScreen>

  <PhoneScreen v-else-if="tab === 'terminal'" title="Terminal" back fill @back="emit('back')">
    <TerminalView v-if="running" :container-id="c.id" :active="active" />
    <div v-else class="pu-empty">Container is not running. Start it to open a terminal.</div>
  </PhoneScreen>

  <PhoneScreen v-else title="Logs" back fill @back="emit('back')">
    <LogViewer :sources="logSources" :active="active" :name="c.name" />
  </PhoneScreen>
</template>

<style scoped>
.pc-state { display: flex; align-items: center; gap: 9px; padding: 0 6px; font-size: 14px; color: var(--c-text-2); }
.pc-state.bad { color: #f87171; }
</style>
