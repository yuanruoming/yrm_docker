<script setup>
// The large buttons at the top of a project or container page.
import Icon from '../Icon.vue'

defineProps({ items: { type: Array, required: true } }) // [{ label, icon, tone?, busy?, disabled?, action }]
</script>

<template>
  <div class="ag" :style="{ '--n': items.length }">
    <button v-for="(i, n) in items" :key="n" :class="[i.tone, { busy: i.busy }]" :disabled="i.disabled || i.busy" @click="i.action()">
      <span class="ag-icon"><Icon v-if="!i.busy" :name="i.icon" :size="20" /></span>
      {{ i.label }}
    </button>
  </div>
</template>

<style scoped>
.ag { display: grid; grid-template-columns: repeat(var(--n), 1fr); gap: 8px; margin-top: 14px; }
.ag button { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 13px 0 11px; border: none; border-radius: 16px; background: var(--ph-card); color: var(--c-text-2); font-size: 12.5px; }
.ag button:active { background: var(--ph-card-2); }
.ag button:disabled:not(.busy) { opacity: 0.4; }
.ag .start { color: #4ade80; }
.ag .stop { color: #f87171; }
.ag-icon { width: 20px; height: 20px; display: grid; place-items: center; }
.busy .ag-icon::after { content: ''; width: 18px; height: 18px; border: 2px solid rgba(255, 255, 255, 0.2); border-top-color: #fff; border-radius: 50%; animation: btn-busy 0.8s linear infinite; }
</style>
