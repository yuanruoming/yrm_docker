<script setup>
// One Compose project on the phone. YAML, .env, terminal and logs are pages of their own.
import { computed } from 'vue'
import ActionMenu from '../ActionMenu.vue'
import CodeArea from '../CodeArea.vue'
import Icon from '../Icon.vue'
import YamlText from '../YamlText'
import EnvEditor from '../docker/EnvEditor.vue'
import LogViewer from '../docker/LogViewer.vue'
import TerminalView from '../docker/TerminalView.vue'
import ActionGrid from './ActionGrid.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneScreen from './PhoneScreen.vue'
import { issueText, summarize } from '../../lib/health'
import { busy, toggleProject } from './run'
import { useProject } from '../docker/useProject'
import {
  allRunning, projectCount, composeMenu, containerContextMenu, containerStatus, externalHint, formatMem, isOrphan, openContainer, portLinks,
  projectKey, projectStatus, runComposeAction, view,
} from '../docker/useDocker'

const props = defineProps({ project: { type: Object, required: true }, active: Boolean })
const emit = defineEmits(['back'])

const {
  p, running, members, logSources, runningMembers, changed, updates, stats, totals, tab, termId,
  yaml, yamlError, yamlLoading, editing, draft, saving, dirty, editorRef, envRef,
  startEdit, cancelEdit, saveYaml, onEditorKey, onEnvSaved,
} = useProject(() => props.project, () => props.active)

const summary = computed(() => {
  const { label } = projectStatus(p.value)
  const parts = [p.value.total ? `${label} · ${projectCount(p.value)}` : label]
  if (running.value && totals.value.has) parts.push(`CPU ${totals.value.cpu.toFixed(1)}%`, formatMem(totals.value.mem))
  return parts.join(' · ')
})

const actions = computed(() => {
  const on = allRunning(p.value)
  const list = [
    { label: 'Update', icon: 'pull', disabled: !p.value.dir || !running.value, action: () => runComposeAction(p.value, 'update') },
    { label: 'Logs', icon: 'logs', disabled: !members.value.length, action: () => { tab.value = 'logs' } },
  ]
  if (p.value.self) return list
  return [
    { label: on ? 'Stop' : 'Start', icon: on ? 'stop' : 'play', tone: on ? 'stop' : 'start', busy: busy[projectKey(p.value)], action: () => toggleProject(p.value) },
    { label: 'Restart', icon: 'restart', disabled: !running.value, action: () => runComposeAction(p.value, 'restart') },
    ...list,
  ]
})

const ports = computed(() => members.value.filter((c) => c.state === 'running').flatMap((c) => portLinks(c).filter((l) => l.href)
  .map((l) => ({ port: l.label.split('→')[0], href: l.href, name: c.composeService || c.name }))))

function serviceRow(c) {
  const issue = summarize([c]).issues[0]
  const st = c.state === 'running' && stats.value[c.id]
  return {
    title: c.composeService || c.name,
    dot: issue ? 'bad' : containerStatus(c).cls,
    bad: !!issue,
    sub: issue ? issueText(issue) : [c.status, st && `${st.cpuPercent.toFixed(1)}%`, st && formatMem(st.memUsage)].filter(Boolean).join(' · '),
    note: isOrphan(p.value, c) ? 'Not in YAML' : c.updateAvailable ? 'Update' : '',
  }
}
</script>

<template>
  <PhoneScreen v-if="tab === 'info'" :title="p.name" back @back="emit('back')">
    <template #actions><ActionMenu v-if="!p.self" :items="composeMenu(p, true)" :dot="changed.length > 0" /></template>

    <p class="pp-state"><i class="pu-dot" :class="projectStatus(p).cls"></i>{{ summary }}</p>
    <ActionGrid :items="actions" />
    <button v-if="changed.length" class="pp-note warn" @click="runComposeAction(p, 'build')"><Icon name="build" :size="16" /><span>Changes not applied</span><b>Build</b></button>
    <button v-if="updates.length" class="pp-note" :disabled="!p.dir || !running" @click="runComposeAction(p, 'update')"><Icon name="pull" :size="16" /><span>Update available</span><b v-if="p.dir && running">Update</b></button>

    <div class="pu-group"><span>Services</span></div>
    <div class="pu-list">
      <PhoneRow v-for="c in members" :key="c.id" v-bind="serviceRow(c)" go @click="openContainer(c)" @contextmenu="containerContextMenu($event, c)" />
      <div v-if="!members.length" class="pu-empty">No containers yet. Start creates them.</div>
    </div>

    <template v-if="ports.length">
      <div class="pu-group"><span>Open</span></div>
      <div class="pu-list">
        <PhoneRow v-for="l in ports" :key="l.port + l.name" :title="`Port ${l.port}`" :sub="members.length > 1 ? l.name : ''" :href="l.href" />
      </div>
    </template>

    <div class="pu-group"><span>Configuration</span></div>
    <div class="pu-list">
      <template v-if="p.dir">
        <PhoneRow :title="p.file" :sub="p.dir" icon="file" go @click="tab = 'yaml'" />
        <PhoneRow title=".env" icon="lock" go @click="tab = 'env'" />
      </template>
      <div v-else class="pu-empty">{{ externalHint(p) }}</div>
      <PhoneRow v-if="runningMembers.length" title="Terminal" icon="terminal" go @click="tab = 'terminal'" />
    </div>
  </PhoneScreen>

  <PhoneScreen v-else-if="tab === 'yaml'" :title="p.file || 'YAML'" back fill @back="emit('back')">
    <template v-if="p.dir" #actions>
      <template v-if="editing">
        <button class="btn" @click="cancelEdit">Cancel</button>
        <button class="btn primary pp-save" :class="{ busy: saving }" :disabled="saving || !dirty" @click="saveYaml">Save</button>
      </template>
      <button v-else class="ps-btn" aria-label="Edit" :disabled="yamlLoading || !!yamlError" @click="startEdit"><Icon name="edit" :size="19" /></button>
    </template>
    <CodeArea v-if="editing" ref="editorRef" v-model="draft" class="pp-code edit" yaml @keydown="onEditorKey" />
    <pre v-else-if="yaml && !yamlError" class="pp-code"><YamlText :text="yaml" /></pre>
    <div v-else class="pu-empty">{{ !p.dir ? externalHint(p) : yamlLoading ? 'Loading…' : yamlError }}</div>
  </PhoneScreen>

  <PhoneScreen v-else-if="tab === 'env'" title=".env" back fill @back="emit('back')">
    <div class="dk pp-fill"><EnvEditor v-if="p.dir" ref="envRef" :dir="p.dir" :active="active" @saved="onEnvSaved" /></div>
  </PhoneScreen>

  <PhoneScreen v-else-if="tab === 'terminal'" title="Terminal" back fill @back="emit('back')">
    <TerminalView v-if="termId" :container-id="termId" :active="active">
      <template #left>
        <select v-if="runningMembers.length > 1" v-model="termId" class="text-in pp-select">
          <option v-for="c in runningMembers" :key="c.id" :value="c.id">{{ c.composeService || c.name }}</option>
        </select>
      </template>
    </TerminalView>
    <div v-else class="pu-empty">No running containers. Start the project first.</div>
  </PhoneScreen>

  <PhoneScreen v-else title="Logs" back fill @back="emit('back')">
    <LogViewer v-if="logSources.length" :sources="logSources" :active="active" :initial-filter="view?.service || ''" :name="p.name" />
    <div v-else class="pu-empty">No containers yet. Start the project to see its logs.</div>
  </PhoneScreen>
</template>

<style scoped>
.pp-state { display: flex; align-items: center; gap: 9px; padding: 0 6px; font-size: 14px; color: var(--c-text-2); }
.pp-note { width: 100%; min-height: 48px; display: flex; align-items: center; gap: 10px; margin-top: 10px; padding: 0 16px; border: none; border-radius: 16px; background: rgba(59, 130, 246, 0.16); color: var(--c-accent-text); font-size: 14.5px; text-align: left; }
.pp-note.warn { background: rgba(245, 158, 11, 0.14); color: var(--c-warn-text); }
.pp-note span { flex: 1; }
.pp-note b { font-weight: 600; }
.pp-save { margin: 0 6px; }
.pp-code { flex: 1; min-height: 0; margin: 0 -14px -10px; padding: 4px 16px 16px; overflow: auto; font: 13px/1.65 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; color: #c8d3f5; white-space: pre; tab-size: 2; }
.pp-code.edit { background: #0a0e16; }
.pp-fill { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.pp-select { width: auto; flex: 1; min-width: 0; height: 38px; background: #161d2d; }
</style>
