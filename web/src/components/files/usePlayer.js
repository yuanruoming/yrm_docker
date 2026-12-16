import { onUnmounted, reactive, ref, watch } from 'vue'
import { playerError } from '../../lib/player'

// State and actions of a <video> or <audio> element whose native controls are not used.

// The volume is the same for everything and is remembered.
const KEY = 'yrm_volume'
const saved = parseFloat(localStorage.getItem(KEY))
const volume = ref(saved >= 0 && saved <= 1 ? saved : 1)
const muted = ref(false)
watch(volume, (v) => localStorage.setItem(KEY, v))

export function usePlayer(el, { onEnded } = {}) {
  const s = reactive({ playing: false, waiting: false, time: 0, duration: 0, buffered: 0, rate: 1, error: '', volume, muted })

  function readBuffer(e) {
    for (let i = 0; i < e.buffered.length; i++) {
      if (e.buffered.start(i) <= e.currentTime + 0.5 && e.buffered.end(i) >= e.currentTime) s.buffered = e.buffered.end(i)
    }
  }

  const read = {
    loadstart: () => Object.assign(s, { time: 0, duration: 0, buffered: 0, error: '', waiting: true }),
    play: () => { s.playing = true },
    pause: () => { s.playing = false },
    waiting: () => { s.waiting = true },
    playing: () => { s.waiting = false },
    canplay: () => { s.waiting = false },
    timeupdate: (e) => {
      s.time = e.currentTime
      readBuffer(e)
    },
    seeked: (e) => { s.time = e.currentTime },
    durationchange: (e) => { s.duration = Number.isFinite(e.duration) ? e.duration : 0 },
    progress: readBuffer,
    ratechange: (e) => { s.rate = e.playbackRate },
    loadedmetadata: (e) => {
      // Browsers play only the sound when they do not know the picture format.
      if (e.tagName === 'VIDEO' && !e.videoWidth) fail(e, playerError(0))
    },
    error: (e) => { if (e.error && e.getAttribute('src')) fail(e, playerError(e.error.code)) },
    ended: () => { s.playing = false; onEnded?.() },
  }
  const handle = (ev) => read[ev.type](ev.target)

  function fail(e, text) {
    e.pause()
    Object.assign(s, { error: text, waiting: false, playing: false })
  }

  watch(el, (now, old) => {
    if (old) {
      for (const name in read) old.removeEventListener(name, handle)
      // Removing the element alone does not stop the sound or the download.
      old.pause()
      old.removeAttribute('src')
      old.load()
      Object.assign(s, { playing: false, waiting: false, error: '', rate: 1 })
    }
    if (now) {
      for (const name in read) now.addEventListener(name, handle)
      Object.assign(now, { volume: volume.value, muted: muted.value })
    }
  }, { flush: 'sync' })
  watch([volume, muted], () => { if (el.value) Object.assign(el.value, { volume: volume.value, muted: muted.value }) })
  onUnmounted(() => { el.value = null })

  // A browser may refuse to start by itself; then it just waits for a click.
  const play = () => el.value?.play().catch(() => { if (el.value?.paused) s.playing = false })

  return Object.assign(s, {
    load(src) {
      el.value.src = src
      play()
    },
    retry() {
      const { time } = s
      el.value.load()
      el.value.currentTime = time
      play()
    },
    play,
    pause: () => el.value?.pause(),
    toggle: () => (s.playing ? el.value?.pause() : play()),
    seek(time) {
      if (!el.value || !s.duration) return
      s.time = Math.min(s.duration, Math.max(0, time))
      el.value.currentTime = s.time
    },
    setRate: (rate) => { if (el.value) el.value.playbackRate = rate },
    setVolume(v) {
      volume.value = Math.round(Math.min(1, Math.max(0, v)) * 100) / 100
      muted.value = false
    },
    toggleMute() {
      if (volume.value) muted.value = !muted.value
      else volume.value = 0.5
    },
  })
}
