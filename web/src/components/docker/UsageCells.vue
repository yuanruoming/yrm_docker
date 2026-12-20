<script setup>
// CPU and memory on a card: two columns that line up whatever else the cards show.
import { computed } from 'vue'
import { usageOf } from './liveStats'
import { formatMem } from './useDocker'

const props = defineProps({ list: { type: Array, required: true } })
const usage = computed(() => usageOf(props.list))
</script>

<template>
  <div class="card-usage">
    <span>{{ usage ? `${usage.cpu.toFixed(1)}%` : '—' }}</span>
    <span>{{ usage ? formatMem(usage.mem) : '—' }}</span>
  </div>
</template>
