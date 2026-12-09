<script setup>
import { computed } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import {
  containers, composeProjects, containerStatus, portLinks, containerMenu, containerContextMenu,
  runContainerAction, openContainer, openProject,
} from './useDocker'

const props = defineProps({ query: { type: String, default: '' } })

const filtered = computed(() => {
  const q = props.query.trim().toLowerCase()
  if (!q) return containers.value
  return containers.value.filter((c) =>
    c.name.toLowerCase().includes(q) ||
    c.image.toLowerCase().includes(q) ||
    (c.composeProject || '').toLowerCase().includes(q)
  )
})

function goProject(c) {
  const p = composeProjects.value.find((x) => x.name.toLowerCase() === (c.composeProject || '').toLowerCase())
  if (p) openProject(p)
}
</script>

<template>
  <div class="ct-page">
    <div class="card-list">
      <div v-for="c in filtered" :key="c.id" class="item-card">
        <div class="item-main" title="Open container" @click="openContainer(c)" @contextmenu="containerContextMenu($event, c)">
          <div class="item-icon"><Icon name="containers" :size="17" /></div>
          <div class="c-meta">
            <div class="c-title">
              <span class="c-name">{{ c.name }}</span>
              <span class="pill" :class="containerStatus(c).cls"><i></i>{{ containerStatus(c).label }}</span>
              <button v-if="c.composeProject" class="badge compose clickable" title="Open project" @click.stop="goProject(c)">{{ c.composeProject }}</button>
            </div>
            <div class="c-sub">{{ c.image }} · {{ c.status }}</div>
          </div>
          <div class="ports" @click.stop>
            <template v-for="pl in portLinks(c)" :key="pl.label">
              <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
              <span v-else class="port muted">{{ pl.label }}</span>
            </template>
          </div>
          <div class="item-actions" @click.stop>
            <button v-if="c.state !== 'running'" class="prim-btn start" title="Start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /><span>Start</span></button>
            <button v-else class="prim-btn stop" title="Stop" @click="runContainerAction(c, 'stop')"><Icon name="stop" :size="11" /><span>Stop</span></button>
            <ActionMenu :items="containerMenu(c)" />
          </div>
        </div>
      </div>
      <div v-if="!filtered.length" class="empty-ok">No containers found.</div>
    </div>
  </div>
</template>
