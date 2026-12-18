<script setup>
// Music player in the bottom left corner. It goes on when the Files window is closed.
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import SlideBar from './SlideBar.vue'
import VolumeControl from './VolumeControl.vue'
import { mediaUrl } from '../../lib/files'
import { clock } from '../../lib/player'
import { download } from './useFiles'
import { usePlayer } from './usePlayer'
import { music, viewer } from './viewer'

const audio = ref(null)
const player = usePlayer(audio, { onEnded: () => go(1) })
const item = computed(() => (music.open ? music.list[music.index] : null))
watch([item, audio], ([it, el]) => { if (it && el) player.load(mediaUrl(it)) }, { flush: 'post' })
watch(() => viewer.kind, (kind) => { if (kind === 'video') player.pause() })

const canGo = (by) => !!music.list[music.index + by]
function go(by) {
  if (canGo(by)) music.index += by
}
</script>

<template>
  <Transition name="mc">
    <section v-if="music.open" class="mc">
      <audio ref="audio"></audio>
      <header class="mc-head">
        <Icon name="music" :size="15" />
        <span class="mc-name">{{ item?.name }}</span>
        <button class="icon-btn" @click="music.open = false"><Icon name="x" :size="14" /></button>
      </header>
      <div v-if="player.error" class="mc-error">
        <span>{{ player.error }}</span>
        <button class="btn small" @click="download([item])"><Icon name="pull" :size="13" /><span>Download</span></button>
      </div>
      <div v-else class="mc-seek">
        <span>{{ clock(player.time) }}</span>
        <SlideBar
          class="mc-bar"
          :value="player.duration ? player.time / player.duration : 0"
          :buffered="player.duration ? player.buffered / player.duration : 0"
          :label="(p) => clock(p * player.duration)"
          @change="(p) => player.seek(p * player.duration)"
        />
        <span>{{ clock(player.duration) }}</span>
      </div>
      <div class="mc-row">
        <button class="icon-btn" :disabled="!canGo(-1)" @click="go(-1)"><Icon name="previous" :size="15" /></button>
        <button class="icon-btn mc-play" :disabled="!!player.error" @click="player.toggle()"><Icon :name="player.playing ? 'pause' : 'play'" :size="16" /></button>
        <button class="icon-btn" :disabled="!canGo(1)" @click="go(1)"><Icon name="next" :size="15" /></button>
        <span v-if="music.list.length > 1" class="mc-dim">{{ music.index + 1 }} / {{ music.list.length }}</span>
        <VolumeControl class="mc-volume" :player="player" />
      </div>
    </section>
  </Transition>
</template>

<style scoped>
/* Like the transfer card in the other corner. */
.mc {
  position: fixed;
  left: 18px;
  bottom: var(--float-bottom);
  z-index: 67;
  width: min(320px, calc(100vw - 36px));
  padding: 8px 8px 8px 14px;
  border: 1px solid var(--c-border-strong);
  border-radius: var(--r-lg);
  background: var(--c-dialog);
  box-shadow: var(--shadow-dialog);
  color: var(--c-text);
}
.mc-head { display: flex; align-items: center; gap: 9px; }
.mc-head > .ico { color: var(--c-accent-text); }
.mc-name { flex: 1; min-width: 0; font-size: var(--fs-sm); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mc-seek { display: flex; align-items: center; gap: 10px; height: 28px; padding-right: 8px; font-size: 12px; color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.mc-bar { flex: 1; }
.mc-error { display: flex; align-items: center; gap: 10px; padding: 4px 6px 8px 0; font-size: 12px; line-height: 1.4; color: var(--c-danger-text); }
.mc-error .btn { flex: none; }
.mc-row { display: flex; align-items: center; gap: 2px; margin-left: -6px; }
.mc-row .icon-btn:disabled { opacity: 0.35; cursor: default; }
.mc-play { color: #fff; }
.mc-dim { margin-left: 8px; font-size: 12px; color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.mc-volume { margin-left: auto; padding-right: 8px; }
.mc-enter-active, .mc-leave-active { transition: opacity 0.18s ease, transform 0.18s ease; }
.mc-enter-from, .mc-leave-to { opacity: 0; transform: translateY(12px); }
.phone .mc { left: 14px; right: 14px; width: auto; }
.phone .mc-volume { display: none; } /* the phone has buttons for it */
</style>
