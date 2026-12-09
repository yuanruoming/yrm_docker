<script setup>
import { computed } from 'vue'

// Minimal area chart for a rolling window of samples (newest on the right).
const props = defineProps({
  values: { type: Array, default: () => [] }, // numbers, oldest first
  capacity: { type: Number, default: 120 }, // how many samples fill the width
  max: { type: Number, default: 100 },
  color: { type: String, default: '#60a5fa' },
})

const W = 300
const H = 100

const points = computed(() => {
  const vals = props.values.slice(-props.capacity)
  const step = W / Math.max(1, props.capacity - 1)
  const offset = (props.capacity - vals.length) * step
  return vals.map((v, i) => {
    const y = H - (Math.min(props.max, Math.max(0, v)) / (props.max || 1)) * (H - 4) - 2
    return [offset + i * step, y]
  })
})

const line = computed(() => points.value.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' '))
const area = computed(() => {
  const p = points.value
  if (p.length < 2) return ''
  return `${p[0][0].toFixed(1)},${H} ${line.value} ${p[p.length - 1][0].toFixed(1)},${H}`
})
</script>

<template>
  <svg class="live-chart" :viewBox="`0 0 ${W} ${H}`" preserveAspectRatio="none" aria-hidden="true">
    <line v-for="g in [25, 50, 75]" :key="g" x1="0" :x2="W" :y1="g" :y2="g" class="grid" />
    <polygon v-if="area" :points="area" :fill="color" fill-opacity="0.14" />
    <polyline v-if="points.length > 1" :points="line" fill="none" :stroke="color" stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
  </svg>
</template>

<style scoped>
.live-chart { display: block; width: 100%; height: 100%; }
.grid { stroke: rgba(255, 255, 255, 0.06); stroke-width: 1; vector-effect: non-scaling-stroke; }
</style>
