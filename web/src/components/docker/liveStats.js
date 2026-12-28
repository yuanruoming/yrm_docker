import { onUnmounted, ref, watch } from 'vue'
import { liveStream } from '../../lib/liveStream'
import { onScreen } from '../../lib/phone'

// One shared live-usage stream (/api/docker/stats/stream) for every Docker page.
// Pages subscribe while visible; the connection closes a few seconds after the
// last one leaves. The latest numbers stay cached, so a page shows them at once
// when it is opened again and simply keeps updating.

export const HOST_WINDOW = 120 // host chart: one sample per second, last 2 minutes

export const statsById = ref({}) // { [containerId]: { id, name, project, cpuPercent, memUsage, memLimit } }
export const hostNow = ref({ cpu: 0, memUsed: 0, memTotal: 0 })
export const hostCpu = ref([])
export const hostMem = ref([])

let source = null
let users = 0
let closeTimer = 0

/** CPU and memory of these containers together, null when there are no numbers. */
export function usageOf(list) {
  const stats = list.filter((c) => c.state === 'running').map((c) => statsById.value[c.id]).filter(Boolean)
  if (!stats.length) return null
  const sum = (key) => stats.reduce((n, st) => n + (st[key] || 0), 0)
  return { cpu: sum('cpuPercent'), mem: sum('memUsage') }
}

function pushSample(listRef, v) {
  const next = listRef.value.length >= HOST_WINDOW ? listRef.value.slice(1) : listRef.value.slice()
  next.push(v)
  listRef.value = next
}

function open() {
  clearTimeout(closeTimer)
  if (source) return
  source = liveStream('/api/docker/stats/stream', {
    host(ev) {
      const d = JSON.parse(ev.data)
      hostNow.value = { cpu: d.cpu ?? hostNow.value.cpu, memUsed: d.memUsed || 0, memTotal: d.memTotal || 0 }
      if (d.cpu !== undefined) pushSample(hostCpu, d.cpu)
      if (d.memTotal) pushSample(hostMem, (d.memUsed / d.memTotal) * 100)
    },
    containers(ev) {
      const list = JSON.parse(ev.data) || []
      const map = {}
      for (const st of list) map[st.id] = st
      statsById.value = map
    },
  })
}

function release() {
  users = Math.max(0, users - 1)
  if (users > 0) return
  clearTimeout(closeTimer)
  closeTimer = setTimeout(() => {
    if (users === 0 && source) {
      source.close()
      source = null
    }
  }, 4000)
}

// Subscribe while active() is true. Returns the shared per-container map.
export function useLiveStats(active) {
  let subscribed = false
  const set = (on) => {
    if (on && !subscribed) { subscribed = true; users++; open() }
    else if (!on && subscribed) { subscribed = false; release() }
  }
  watch(() => !!active() && onScreen.value, set, { immediate: true })
  onUnmounted(() => set(false))
  return statsById
}
