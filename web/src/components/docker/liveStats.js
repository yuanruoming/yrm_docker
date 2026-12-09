import { onUnmounted, ref, watch } from 'vue'

// Live per-container CPU / memory from the stats stream, connected only while
// active() is true. Returns a ref: { [containerId]: { cpuPercent, memUsage, memLimit } }.
export function useLiveStats(active) {
  const byId = ref({})
  let source = null

  function stop() {
    if (source) source.close()
    source = null
  }

  function start() {
    stop()
    source = new EventSource('/api/docker/stats/stream')
    source.addEventListener('containers', (ev) => {
      const map = {}
      for (const st of JSON.parse(ev.data) || []) map[st.id] = st
      byId.value = map
    })
  }

  watch(active, (on) => (on ? start() : stop()), { immediate: true })
  onUnmounted(stop)
  return byId
}
