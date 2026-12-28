import { apiFetch } from './api'

const RETRY = 3000

/** Server-Sent Events that always come back. A browser connects again by itself after a
 *  lost connection, but takes any other answer as final, like the 502 of a proxy while
 *  the panel restarts. onBack runs after every gap: whatever happened in it was missed. */
export function liveStream(url, listeners, onBack) {
  let source = null
  let timer = 0
  let closed = false
  let missed = false
  const connect = () => {
    source = new EventSource(url)
    source.onopen = () => {
      if (missed) onBack?.()
      missed = false
    }
    source.onerror = () => {
      missed = true
      if (source.readyState !== EventSource.CLOSED) return
      timer = setTimeout(async () => {
        // Shows the login page when the session has ended.
        await apiFetch('/api/docker/tasks').catch(() => {})
        if (!closed) connect()
      }, RETRY)
    }
    for (const [name, fn] of Object.entries(listeners)) source.addEventListener(name, fn)
  }
  connect()
  return {
    close() {
      closed = true
      clearTimeout(timer)
      source.close()
    },
  }
}
