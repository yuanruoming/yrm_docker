<script setup>
// Round Start / Stop button at the end of a row.
import Icon from '../Icon.vue'

defineProps({ on: Boolean, busy: Boolean })
</script>

<template>
  <button class="rb" :class="{ start: !on, busy }" :disabled="busy" :aria-label="on ? 'Stop' : 'Start'">
    <Icon v-if="!busy" :name="on ? 'stop' : 'play'" :size="15" />
  </button>
</template>

<style scoped>
.rb { position: relative; width: 42px; height: 42px; flex: none; display: grid; place-items: center; border: none; border-radius: 50%; background: var(--ph-card-2); color: var(--c-text-2); }
.rb::before { content: ''; position: absolute; inset: -8px; } /* easier to hit than the circle */
.rb.start { background: rgba(74, 222, 128, 0.16); color: #4ade80; }
.rb.busy::after { content: ''; width: 17px; height: 17px; border: 2px solid rgba(255, 255, 255, 0.2); border-top-color: #fff; border-radius: 50%; animation: btn-busy 0.8s linear infinite; }
</style>
