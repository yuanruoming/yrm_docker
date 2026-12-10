<script setup>
import { computed, onMounted } from 'vue'
import { about, loadAbout, versionLabel } from '../../lib/about'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import {
  composeProjects, containersOf, projectKey, projectStatus, portLinks,
  externalHint, SELF_HINT, composeMenu, composeContextMenu, runComposeAction, openProject, allRunning, updatesOf,
} from './useDocker'

const props = defineProps({ query: { type: String, default: '' } })
onMounted(() => loadAbout())

const filtered = computed(() => {
  const q = props.query.trim().toLowerCase()
  if (!q) return composeProjects.value
  return composeProjects.value.filter((p) =>
    p.name.toLowerCase().includes(q) || (p.dir || '').toLowerCase().includes(q)
  )
})

// Published ports of all services, for the quick links on the card.
function projectPorts(p) {
  const out = []
  for (const c of containersOf(p)) {
    for (const pl of portLinks(c)) if (pl.href) out.push(pl)
  }
  return out
}
</script>

<template>
  <div class="ct-page">
    <div class="card-list">
      <div v-for="p in filtered" :key="projectKey(p)" class="item-card">
        <div class="item-main" @click="openProject(p)" @contextmenu="composeContextMenu($event, p)">
          <div class="item-icon"><Icon name="compose" :size="17" /></div>
          <div class="c-meta">
            <div class="c-title">
              <span class="c-name">{{ p.name }}</span>
              <span class="pill" :class="projectStatus(p).cls">
                <i></i>{{ projectStatus(p).label }}<template v-if="p.total"> · {{ p.running }}/{{ p.total }}</template>
              </span>
              <span v-if="p.self" class="badge compose">This app</span>
              <span v-if="!p.dir" class="badge" :title="externalHint(p)">External</span>
              <span v-if="updatesOf(p).length" class="pill update">Update available</span>
            </div>
            <div class="c-sub" :title="!p.dir ? externalHint(p) : ''">{{ p.dir ? `${p.dir}/${p.file}` : (p.configFiles || 'Compose file not mounted in yrm_docker') }}<template v-if="p.self && about"> · {{ versionLabel(about) }}</template></div>
          </div>
          <div class="ports" @click.stop>
            <a v-for="pl in projectPorts(p)" :key="pl.label" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
          </div>
          <div class="item-actions" @click.stop>
            <button v-if="!allRunning(p)" class="prim-btn start" :disabled="p.self" :title="p.self ? SELF_HINT : ''" @click="runComposeAction(p, 'up')">
              <Icon name="play" :size="12" /><span>Start</span>
            </button>
            <button v-else class="prim-btn stop" :disabled="p.self" :title="p.self ? SELF_HINT : ''" @click="runComposeAction(p, 'stop')">
              <Icon name="stop" :size="11" /><span>Stop</span>
            </button>
            <ActionMenu :items="composeMenu(p)" />
          </div>
        </div>
      </div>
      <div v-if="!filtered.length" class="empty-ok">No compose stacks found.</div>
    </div>
  </div>
</template>
