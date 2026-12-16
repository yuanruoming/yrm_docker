<script setup>
import { computed } from 'vue'
import Icon from '../Icon.vue'
import SlideBar from './SlideBar.vue'

const props = defineProps({ player: { type: Object, required: true } })
const level = computed(() => (props.player.muted ? 0 : props.player.volume))
</script>

<template>
  <div class="vc">
    <button class="icon-btn" tabindex="-1" @click="player.toggleMute()"><Icon :name="level ? 'volume' : 'volume-off'" :size="17" /></button>
    <SlideBar class="vc-bar" :value="level" live @change="player.setVolume" />
  </div>
</template>

<style scoped>
.vc { display: flex; align-items: center; gap: 4px; }
.vc-bar { width: 72px; }
</style>
