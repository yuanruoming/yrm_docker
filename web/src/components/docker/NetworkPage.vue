<script setup>
import { computed, ref } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import { openContextMenu } from '../../lib/menu'
import { networks, occupiedPorts, removeNetwork } from './useDocker'

const props = defineProps({ query: { type: String, default: '' } })
const sub = defineModel('sub', { type: String, default: 'networks' })

const expanded = ref({})

const filteredNetworks = computed(() => {
  const q = props.query.trim().toLowerCase()
  if (!q) return networks.value
  return networks.value.filter((n) =>
    n.name.toLowerCase().includes(q) ||
    (n.subnet || '').includes(q) ||
    n.containers.some((c) => c.name.toLowerCase().includes(q))
  )
})

const filteredPorts = computed(() => {
  const q = props.query.trim().toLowerCase()
  if (!q) return occupiedPorts.value
  return occupiedPorts.value.filter((p) =>
    String(p.hostPort).includes(q) || p.container.toLowerCase().includes(q) || (p.project || '').toLowerCase().includes(q)
  )
})

function toggle(n) {
  expanded.value = { ...expanded.value, [n.id]: !expanded.value[n.id] }
}

function portHref(p) {
  return p.protocol === 'tcp' ? `${window.location.protocol}//${window.location.hostname}:${p.hostPort}` : ''
}

function networkMenu(n) {
  const inUse = n.containers.length > 0
  return [{
    label: 'Delete',
    icon: 'trash',
    danger: true,
    disabled: n.system || inUse,
    hint: n.system ? 'Built-in networks cannot be deleted.' : 'Network is in use. Remove its containers first.',
    action: () => removeNetwork(n),
  }]
}
</script>

<template>
  <div class="ct-page">
    <div class="seg net-seg">
      <button :class="{ on: sub === 'networks' }" @click="sub = 'networks'">Networks ({{ networks.length }})</button>
      <button :class="{ on: sub === 'ports' }" @click="sub = 'ports'">Ports ({{ occupiedPorts.length }})</button>
    </div>

    <div v-if="sub === 'networks'" class="card-list">
      <div v-for="n in filteredNetworks" :key="n.id" class="item-card" :class="{ open: expanded[n.id] }">
        <div class="item-main" @click="toggle(n)" @contextmenu="openContextMenu($event, networkMenu(n))">
          <Icon name="chevron" :size="15" class="chev" />
          <div class="item-icon"><Icon name="network" :size="17" /></div>
          <div class="c-meta">
            <div class="c-title">
              <span class="c-name">{{ n.name }}</span>
              <span class="pill stopped">{{ n.driver }}</span>
              <span v-if="n.system" class="badge">Built-in</span>
              <span v-if="n.internal" class="badge">Internal</span>
              <span v-if="n.project" class="badge compose">{{ n.project }}</span>
            </div>
            <div class="c-sub">
              <template v-if="n.subnet">{{ n.subnet }}<template v-if="n.gateway"> · gateway {{ n.gateway }}</template></template>
              <template v-else>No subnet</template>
            </div>
          </div>
          <span class="net-count" :class="{ zero: !n.containers.length }">
            {{ n.containers.length }} container{{ n.containers.length === 1 ? '' : 's' }}
          </span>
          <div class="item-actions" @click.stop>
            <ActionMenu :items="networkMenu(n)" />
          </div>
        </div>
        <div v-if="expanded[n.id]" class="item-detail">
          <div v-for="c in n.containers" :key="c.id" class="sub-row">
            <span class="dot" :class="c.state === 'running' ? 'running' : ''"></span>
            <div class="c-meta"><div class="sub-name">{{ c.name }}</div></div>
            <code v-if="c.ip" class="net-ip">{{ c.ip }}</code>
          </div>
          <div v-if="!n.containers.length" class="sub-empty">No containers attached.</div>
        </div>
      </div>
      <div v-if="!filteredNetworks.length" class="empty-ok">No networks found.</div>
    </div>

    <div v-else class="card-list">
      <div v-for="(p, idx) in filteredPorts" :key="idx" class="item-card">
        <div class="item-main static port-row">
          <a v-if="portHref(p)" class="port-big" :href="portHref(p)" target="_blank" rel="noopener">
            {{ p.hostPort }}<Icon name="link" :size="11" />
          </a>
          <span v-else class="port-big muted">{{ p.hostPort }}</span>
          <span class="port-arrow">→ {{ p.containerPort }}/{{ p.protocol }}</span>
          <div class="c-meta">
            <div class="c-title">
              <span class="dot" :class="p.state === 'running' ? 'running' : ''"></span>
              <span class="c-name">{{ p.container }}</span>
              <span v-if="p.project" class="badge compose">{{ p.project }}</span>
            </div>
          </div>
        </div>
      </div>
      <div v-if="!filteredPorts.length" class="empty-ok">No published ports.</div>
    </div>
  </div>
</template>
