<script setup>
import { shortImage } from '../../lib/image'
import { ref } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import DetailTabs from './DetailTabs.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import EnvEditor from './EnvEditor.vue'
import CodeArea from '../CodeArea.vue'
import YamlText from '../YamlText'
import { PROJECT_TABS as TABS, useProject } from './useProject'
import {
  view, projectStatus, containerStatus, portLinks, externalHint,
  composeMenu, runComposeAction, runServiceAction, openContainer, formatMem,
  allRunning, projectCount, addToHomeItem,
} from './useDocker'
import { openContextMenu } from '../../lib/menu'

const props = defineProps({
  project: { type: Object, required: true },
  active: Boolean, // window open and this view shown
})

const {
  p, members, logSources, runningMembers, changed, updates, stats, totals, tab, termId,
  yaml, yamlError, yamlLoading, editing, draft, saving, dirty, editorRef, envRef,
  startEdit, cancelEdit, saveYaml, onEditorKey, onEnvSaved,
} = useProject(() => props.project, () => props.active)

function serviceMenu(ev, c) {
  const on = c.state === 'running'
  if (p.value.self) {
    return openContextMenu(ev, [
      { label: 'Terminal', icon: 'terminal', disabled: !on, action: () => showTerminal(c) },
      { label: 'Logs', icon: 'logs', action: () => showLogs(c) },
      { label: 'Open Container', icon: 'containers', action: () => openContainer(c) },
    ])
  }
  openContextMenu(ev, [
    on
      ? { label: 'Stop', icon: 'stop', action: () => runServiceAction(p.value, c, 'stop') }
      : { label: 'Start', icon: 'play', action: () => runServiceAction(p.value, c, 'up') },
    { label: 'Restart', icon: 'restart', disabled: !on, action: () => runServiceAction(p.value, c, 'restart') },
    { sep: true },
    { label: 'Terminal', icon: 'terminal', disabled: !on, action: () => showTerminal(c) },
    { label: 'Logs', icon: 'logs', action: () => showLogs(c) },
    { label: 'Open Container', icon: 'containers', action: () => openContainer(c) },
    { sep: true },
    addToHomeItem(c),
  ])
}

// ---- Logs: a service picked on Info pre-filters the merged view ----
const logFilter = ref(view.value?.service || '')

function showLogs(c) {
  logFilter.value = c.id
  tab.value = 'logs'
}

function showTerminal(c) {
  termId.value = c.id
  tab.value = 'terminal'
}
</script>

<template>
  <div class="dt">
    <div class="dt-head">
      <div class="item-icon"><Icon name="compose" :size="18" /></div>
      <div class="c-meta">
        <div class="c-title">
          <span class="dt-name">{{ p.name }}</span>
          <span class="pill" :class="projectStatus(p).cls"><i></i>{{ projectStatus(p).label }}<template v-if="p.total"> · {{ projectCount(p) }}</template></span>
          <span v-if="p.self" class="badge compose">This app</span>
          <span v-if="!p.dir" class="badge">External</span>
          <button
            v-if="changed.length"
            class="pill partial pill-btn"
            @click="runComposeAction(p, 'build')"
          ><Icon name="build" :size="11" />Changes not applied</button>
          <button
            v-if="updates.length"
            class="pill update pill-btn"
            :disabled="!p.dir || !p.running"
            @click="runComposeAction(p, 'update')"
          ><Icon name="update" :size="11" />Update available</button>
        </div>
        <div class="c-sub">{{ p.dir ? `${p.dir}/${p.file}` : (p.configFiles || 'Compose file not mounted in yrm_docker') }}</div>
      </div>
      <div class="item-actions">
        <template v-if="!p.self">
          <button v-if="!allRunning(p)" class="prim-btn start" @click="runComposeAction(p, 'up')">
          <Icon name="play" :size="12" /><span>Start</span>
        </button>
          <button v-else class="prim-btn stop" @click="runComposeAction(p, 'stop')">
          <Icon name="stop" :size="11" /><span>Stop</span>
        </button>
        </template>
        <ActionMenu :items="composeMenu(p, true)" :dot="changed.length > 0" />
      </div>
    </div>

    <!-- INFO -->
    <div v-if="tab === 'info'" class="dt-body">
      <div class="dt-bar">
        <DetailTabs v-model="tab" :tabs="TABS" />
        <span class="dt-spacer"></span>
        <span class="pj-line">
          <b>{{ p.running || 0 }}</b> of {{ members.length }} running
          <template v-if="totals.has"> · CPU <b>{{ totals.cpu.toFixed(1) }}%</b> · Memory <b>{{ formatMem(totals.mem) }}</b></template>
        </span>
      </div>
      <div class="dt-scroll">
        <div class="card svc-table">
          <div class="svc-row svc-headrow">
            <span></span><span>Service</span><span>Status</span><span>Image</span><span>Ports</span><span class="num">CPU</span><span class="num">Memory</span><span></span>
          </div>
          <div v-for="c in members" :key="c.id" class="svc-row" @contextmenu="serviceMenu($event, c)">
            <span class="dot" :class="containerStatus(c).cls"></span>
            <button class="svc-name" @click="openContainer(c)">{{ c.composeService || c.name }}</button>
            <span class="svc-cell">{{ c.status }}</span>
            <span class="svc-cell muted svc-img" :title="c.image"><span>{{ shortImage(c.image) }}</span><span v-if="c.updateAvailable" class="pill update">Update</span></span>
            <span class="ports">
              <template v-for="pl in portLinks(c)" :key="pl.label">
                <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener">{{ pl.label }}<Icon name="link" :size="10" /></a>
                <span v-else class="port muted">{{ pl.label }}</span>
              </template>
              <span v-if="!portLinks(c).length" class="muted">—</span>
            </span>
            <span class="num">{{ stats[c.id] ? stats[c.id].cpuPercent.toFixed(1) + '%' : '—' }}</span>
            <span class="num">{{ stats[c.id] ? formatMem(stats[c.id].memUsage) : '—' }}</span>
            <span class="svc-acts">
              <template v-if="!p.self">
                <button v-if="c.state === 'running'" class="mini-btn" @click="runServiceAction(p, c, 'stop')"><Icon name="stop" :size="11" /></button>
                <button v-else class="mini-btn" @click="runServiceAction(p, c, 'up')"><Icon name="play" :size="11" /></button>
              </template>
              <button class="mini-btn" :disabled="c.state !== 'running'" @click="showTerminal(c)"><Icon name="terminal" :size="14" /></button>
              <button class="mini-btn" @click="showLogs(c)"><Icon name="logs" :size="14" /></button>
            </span>
          </div>
          <div v-if="!members.length" class="sub-empty">No containers yet. Click Start to create them.</div>
        </div>
      </div>
    </div>

    <!-- YAML -->
    <div v-else-if="tab === 'yaml'" class="dt-body">
      <div class="dt-bar">
        <DetailTabs v-model="tab" :tabs="TABS" />
        <span class="dt-spacer"></span>
        <template v-if="p.dir">
          <template v-if="editing">
            <span class="muted dt-hint">{{ dirty ? 'Unsaved changes' : 'Editing' }}</span>
            <button class="btn small" @click="cancelEdit">Cancel</button>
            <button class="btn small primary" :class="{ busy: saving }" :disabled="saving || !dirty" @click="saveYaml">Save</button>
          </template>
          <button v-else class="btn small" :disabled="yamlLoading || !!yamlError" @click="startEdit"><Icon name="edit" :size="13" /><span>Edit</span></button>
        </template>
      </div>
      <template v-if="p.dir">
        <CodeArea
          v-if="editing"
          ref="editorRef"
          v-model="draft"
          class="dt-yaml dt-yaml-edit"
          yaml
          @keydown="onEditorKey"
        />
        <pre v-else-if="yaml && !yamlError" class="dt-yaml"><YamlText :text="yaml" /></pre>
        <pre v-else class="dt-yaml">{{ yamlLoading ? 'Loading…' : yamlError }}</pre>
      </template>
      <div v-else class="empty-ok dt-msg">{{ externalHint(p) }}</div>
    </div>

    <!-- .ENV -->
    <template v-else-if="tab === 'env'">
      <EnvEditor v-if="p.dir" ref="envRef" :dir="p.dir" :active="active" @saved="onEnvSaved">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </EnvEditor>
      <div v-else class="dt-body">
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok dt-msg">{{ externalHint(p) }}</div>
      </div>
    </template>

    <!-- TERMINAL -->
    <div v-else-if="tab === 'terminal'" class="dt-body">
      <TerminalView v-if="termId" :container-id="termId" :active="active">
        <template #left>
          <DetailTabs v-model="tab" :tabs="TABS" />
          <select v-if="runningMembers.length > 1" v-model="termId" class="text-in dt-select">
            <option v-for="c in runningMembers" :key="c.id" :value="c.id">{{ c.composeService || c.name }}</option>
          </select>
        </template>
      </TerminalView>
      <template v-else>
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok">No running containers. Start the project first.</div>
      </template>
    </div>

    <!-- LOGS: merged, prefixed by service -->
    <div v-else-if="tab === 'logs'" class="dt-body">
      <LogViewer v-if="logSources.length" :sources="logSources" :active="active" :initial-filter="logFilter" :name="p.name">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </LogViewer>
      <template v-else>
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok">No containers yet. Start the project to see its logs.</div>
      </template>
    </div>
  </div>
</template>
