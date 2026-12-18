<script setup>
// Docker › Overview on the phone: usage, problems, storage and the engine.
import { computed, watch } from 'vue'
import PhoneRow from './PhoneRow.vue'
import PhoneTiles from './PhoneTiles.vue'
import { issueText, summarize } from '../../lib/health'
import {
  containerContextMenu, containers, disk, diskError, diskTotal, DISK_KINDS, formatBytes, loadDiskUsage, openCleanup, openContainer, overview,
} from '../docker/useDocker'

const props = defineProps({ active: Boolean })

const health = computed(() => summarize(containers.value))
watch(() => props.active, (on) => { if (on) loadDiskUsage() }, { immediate: true })
</script>

<template>
  <PhoneTiles />

  <template v-if="health.issues.length">
    <div class="pu-group"><span>Needs attention</span></div>
    <div class="pu-list">
      <PhoneRow v-for="c in health.issues" :key="c.id" :title="c.name" :sub="issueText(c)" bad dot="bad" go @click="openContainer(c, 'logs')" @contextmenu="containerContextMenu($event, c)" />
    </div>
  </template>

  <div class="pu-group">
    <span>Docker storage</span>
    <span v-if="disk">{{ formatBytes(diskTotal.size) }}</span>
  </div>
  <div class="pu-list">
    <PhoneRow v-for="k in DISK_KINDS" :key="k.key" :title="k.label" :value="disk ? formatBytes(disk[k.key].size) : diskError ? '—' : '…'" />
  </div>
  <button class="pu-wide" :disabled="!disk" @click="openCleanup">Clean Up</button>

  <div class="pu-group"><span>Engine</span></div>
  <div class="pu-list">
    <PhoneRow title="Docker" :value="overview.serverVersion || '—'" />
    <PhoneRow title="System" :value="overview.operatingSystem || '—'" />
    <PhoneRow title="Containers" :value="`${health.running} of ${health.total} running`" />
  </div>
</template>
