<script setup>
// Video player with our own controls, also in full screen (the whole frame goes full screen).
// Space play / pause, ← → 5 seconds, ↑ ↓ volume, M mute, F full screen.
import { computed, onUnmounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ViewerFrame from './ViewerFrame.vue'
import CannotShow from './CannotShow.vue'
import SlideBar from './SlideBar.vue'
import VolumeControl from './VolumeControl.vue'
import { mediaUrl } from '../../lib/files'
import { clock } from '../../lib/player'
import { usePlayer } from './usePlayer'
import { viewer } from './viewer'

const RATES = [0.5, 0.75, 1, 1.25, 1.5, 2]

const frame = ref(null)
const video = ref(null)
const player = usePlayer(video)
const item = computed(() => (viewer.kind === 'video' ? viewer.list[viewer.index] : null))
const position = computed(() => (player.duration ? player.time / player.duration : 0))

watch([item, video], ([it, el]) => { if (it && el) player.load(mediaUrl(it)) }, { flush: 'post' })

const canGo = (by) => !!viewer.list[viewer.index + by]
function go(by) {
  if (canGo(by)) viewer.index += by
}

// ---- Full screen ----
const full = ref(false)
const onFull = () => { full.value = !!document.fullscreenElement }
document.addEventListener('fullscreenchange', onFull)
function toggleFull() {
  if (document.fullscreenElement) document.exitFullscreen()
  else frame.value?.root?.requestFullscreen().catch(() => {})
}

// ---- The controls hide while nothing is touched ----
const awake = ref(true)
const overBar = ref(false)
const ratesOpen = ref(false)
let timer = 0
function wake() {
  awake.value = true
  clearTimeout(timer)
  timer = setTimeout(() => { awake.value = false }, 2500)
}
const idle = computed(() => !awake.value && player.playing && !overBar.value && !ratesOpen.value && !player.error)
watch(item, () => {
  ratesOpen.value = false
  overBar.value = false
  wake()
})
onUnmounted(() => {
  clearTimeout(timer)
  document.removeEventListener('fullscreenchange', onFull)
})

function keys(e) {
  const run = {
    ' ': () => !e.repeat && player.toggle(),
    ArrowLeft: () => player.seek(player.time - 5),
    ArrowRight: () => player.seek(player.time + 5),
    ArrowUp: () => player.setVolume(player.volume + 0.05),
    ArrowDown: () => player.setVolume(player.volume - 0.05),
    m: () => player.toggleMute(),
    f: toggleFull,
  }[e.key.length === 1 ? e.key.toLowerCase() : e.key]
  return run && (() => {
    wake()
    run()
  })
}

function pickRate(r) {
  player.setRate(r)
  ratesOpen.value = false
}
</script>

<template>
  <ViewerFrame ref="frame" kind="video" overlay :idle="idle" :keys="keys">
    <div class="vv" @pointermove="wake" @pointerdown="ratesOpen = false">
      <video v-show="!player.error" ref="video" playsinline @click="player.toggle()" @dblclick="toggleFull"></video>
      <CannotShow v-if="player.error && item" :item="item" icon="film" :text="player.error">
        <button class="btn" @click="player.retry()"><Icon name="restart" :size="13" /><span>Try Again</span></button>
      </CannotShow>
      <span v-else-if="player.waiting" class="vv-spin"></span>
      <button v-else-if="!player.playing" class="vv-big" tabindex="-1" @click="player.play()"><Icon name="play" :size="30" /></button>
    </div>
    <div v-if="!player.error" class="vv-bar" :class="{ idle }" @pointermove="wake" @pointerenter="overBar = true" @pointerleave="overBar = false">
      <SlideBar
        :value="position"
        :buffered="player.duration ? player.buffered / player.duration : 0"
        :label="(p) => clock(p * player.duration)"
        @change="(p) => player.seek(p * player.duration)"
      />
      <div class="vv-row">
        <button v-if="viewer.list.length > 1" class="icon-btn" tabindex="-1" :disabled="!canGo(-1)" @click="go(-1)"><Icon name="previous" :size="16" /></button>
        <button class="icon-btn" tabindex="-1" @click="player.toggle()"><Icon :name="player.playing ? 'pause' : 'play'" :size="18" /></button>
        <button v-if="viewer.list.length > 1" class="icon-btn" tabindex="-1" :disabled="!canGo(1)" @click="go(1)"><Icon name="next" :size="16" /></button>
        <VolumeControl class="vv-volume" :player="player" />
        <span class="vv-time">{{ clock(player.time) }} / {{ clock(player.duration) }}</span>
        <span class="vv-space"></span>
        <div class="vv-rates">
          <button class="vv-rate" tabindex="-1" @click="ratesOpen = !ratesOpen">{{ player.rate }}×</button>
          <div v-if="ratesOpen" class="vv-menu">
            <button v-for="r in RATES" :key="r" tabindex="-1" :class="{ on: r === player.rate }" @click="pickRate(r)">{{ r }}×</button>
          </div>
        </div>
        <button class="icon-btn" tabindex="-1" @click="toggleFull"><Icon :name="full ? 'shrink' : 'expand'" :size="16" /></button>
      </div>
    </div>
  </ViewerFrame>
</template>

<style scoped>
.vv { position: relative; flex: 1; min-height: 0; display: grid; place-items: center; }
.vv > * { grid-area: 1 / 1; }
.vv video { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; }
.vv-big, .vv-spin { position: relative; }
.vv-big { display: grid; place-items: center; width: 72px; height: 72px; padding-left: 4px; border: none; border-radius: 50%; background: rgba(20, 25, 38, 0.75); color: #fff; cursor: pointer; }
.vv-big:hover { background: var(--c-accent); }
.vv-spin { width: 42px; height: 42px; border-radius: 50%; border: 3px solid rgba(255, 255, 255, 0.2); border-top-color: #fff; animation: vv-rot 0.8s linear infinite; pointer-events: none; }
@keyframes vv-rot { to { transform: rotate(360deg); } }
.vv-bar { position: absolute; inset: auto 0 0; padding: 44px 20px 12px; background: linear-gradient(transparent, rgba(0, 0, 0, 0.72) 45%, rgba(0, 0, 0, 0.88)); transition: opacity 0.2s ease; }
.vv-bar.idle { opacity: 0; pointer-events: none; }
.vv-row { display: flex; align-items: center; gap: 6px; margin: 4px -6px 0; }
.vv-row .icon-btn:disabled { opacity: 0.35; cursor: default; }
.vv-time { margin-left: 10px; font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.vv-space { flex: 1; }
.vv-rates { position: relative; }
.vv-rate { min-width: 48px; height: 28px; border: none; border-radius: 8px; background: none; color: var(--c-text-2); font-size: var(--fs-sm); cursor: pointer; }
.vv-rate:hover { background: var(--c-hover); color: #fff; }
.vv-menu { position: absolute; right: 0; bottom: 36px; display: flex; flex-direction: column-reverse; padding: 5px; border: 1px solid var(--c-border-strong); border-radius: var(--r-md); background: var(--c-dialog); }
.vv-menu button { width: 72px; height: 30px; border: none; border-radius: 7px; background: none; color: var(--c-text); font-size: var(--fs-sm); cursor: pointer; }
.vv-menu button:hover { background: var(--c-hover); }
.vv-menu button.on { color: var(--c-accent-text); }
.phone .vv-volume { display: none; } /* the phone has buttons for it */
</style>
