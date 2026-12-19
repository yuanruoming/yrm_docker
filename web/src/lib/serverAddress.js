import { ref } from 'vue'
import { apiFetch } from './api'
import { isLanIp, portHost } from './appUrl'

// The server's own address, for links to published ports when the panel is opened with a
// domain. From inside its container the panel cannot find it out.
export const serverAddress = ref('')

export async function saveServerAddress(host) {
  await apiFetch('/api/settings', { method: 'PUT', body: JSON.stringify({ server_address: host }) })
  serverAddress.value = host
}

/** Takes over the saved address. Without one, the IP the panel was opened with is kept;
 *  once saved it never changes by itself. */
export function loadServerAddress(saved) {
  serverAddress.value = saved || ''
  const host = window.location.hostname
  if (!saved && isLanIp(host)) saveServerAddress(host).catch(() => {})
}

// Services publish plain HTTP on their ports; the panel itself may sit behind HTTPS.
export const portUrl = (port) => `http://${portHost(window.location.hostname, serverAddress.value)}:${port}`
