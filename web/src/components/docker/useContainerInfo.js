import { computed, ref, watch } from 'vue'
import { apiFetch } from '../../lib/api'
import { portUrl } from '../../lib/serverAddress'
import { isDatabasePort } from '../../lib/webPort'

const RESTART_LABELS = {
  'no': 'Never',
  'always': 'Always',
  'unless-stopped': 'Unless stopped',
  'on-failure': 'On failure',
}

// container id → restart policy; module-wide so it survives leaving the page
const restartCache = new Map()

/** The basics of one container, for both layouts (the full config is in the compose YAML).
 *  Everything but the restart policy is in the container list, so the page never changes
 *  height while it loads. container and active are getters. */
export function useContainerInfo(container, active) {
  const c = computed(container)
  const restart = ref(restartCache.get(c.value.id) || '')
  const error = ref('')

  async function load() {
    error.value = ''
    try {
      const i = await apiFetch(`/api/docker/containers/${encodeURIComponent(c.value.id)}`)
      const name = i.HostConfig?.RestartPolicy?.Name || 'no'
      restart.value = RESTART_LABELS[name] || name
      restartCache.set(c.value.id, restart.value)
    } catch (e) {
      error.value = e.message
    }
  }
  watch(() => [active(), c.value.id, c.value.state], ([on]) => { if (on) load() }, { immediate: true })

  // "8080→80/tcp" (published) or "80/tcp" (exposed only) → one table row each.
  const portRows = computed(() => (c.value.ports || []).map((p) => {
    let m = /^(\d+)→(\d+)\/(\w+)$/.exec(p)
    if (m) {
      const db = m[3] === 'tcp' && isDatabasePort(m[2])
      const href = m[3] === 'tcp' && !db ? portUrl(m[1]) : ''
      return { key: p, host: m[1], container: m[2], proto: m[3], href, db }
    }
    m = /^(\d+)\/(\w+)$/.exec(p)
    if (m) return { key: p, host: '—', container: m[1], proto: m[2], href: '' }
    return { key: p, host: p, container: '', proto: '', href: '' }
  }))

  const details = computed(() => ({
    created: c.value.created ? new Date(c.value.created * 1000).toLocaleString() : '—',
    restart: restart.value || '…',
    nets: (c.value.networks || []).map((n) => ({ name: n.name, ip: n.ip || '' })),
    mounts: c.value.mounts || [],
  }))

  return { c, error, portRows, details }
}
