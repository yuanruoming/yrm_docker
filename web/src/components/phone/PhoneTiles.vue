<script setup>
// CPU and memory of the server.
import { computed } from 'vue'
import { hostNow } from '../docker/liveStats'

const GB = 1024 ** 3
const tiles = computed(() => {
  const { cpu, memUsed, memTotal } = hostNow.value
  return [
    { label: 'CPU', percent: memTotal ? cpu : 0, value: memTotal ? `${Math.round(cpu)}%` : '—', color: '#60a5fa' },
    {
      label: memTotal ? `of ${Math.round(memTotal / GB)} GB` : 'Memory',
      percent: memTotal ? (memUsed / memTotal) * 100 : 0,
      value: memTotal ? `${(memUsed / GB).toFixed(1)} GB` : '—',
      color: '#a78bfa',
    },
  ]
})
</script>

<template>
  <div class="pt">
    <div v-for="t in tiles" :key="t.color" class="pt-tile">
      <svg viewBox="0 0 42 42" aria-hidden="true">
        <circle cx="21" cy="21" r="15.915" stroke="rgba(255,255,255,0.09)" />
        <circle cx="21" cy="21" r="15.915" :stroke="t.color" class="val" :stroke-dasharray="`${t.percent} 100`" />
      </svg>
      <div><b>{{ t.value }}</b><span>{{ t.label }}</span></div>
    </div>
  </div>
</template>

<style scoped>
.pt { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.pt-tile { display: flex; align-items: center; gap: 12px; min-width: 0; padding: 14px; border-radius: 18px; background: var(--ph-card); }
.pt svg { width: 48px; height: 48px; flex: none; transform: rotate(-90deg); }
.pt circle { fill: none; stroke-width: 5; }
.pt .val { transition: stroke-dasharray 0.4s ease; }
.pt b, .pt span { display: block; white-space: nowrap; }
.pt b { font-size: 19px; font-weight: 600; line-height: 1.25; font-variant-numeric: tabular-nums; }
.pt span { font-size: 13px; color: var(--c-text-3); }
</style>
