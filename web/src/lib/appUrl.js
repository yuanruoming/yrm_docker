const IPV4 = /^\d{1,3}(\.\d{1,3}){3}$/

/** An IP somebody can open from another machine (not 127.x). */
export const isIp = (host) => (IPV4.test(host) && !host.startsWith('127.')) || (host.startsWith('[') && host !== '[::1]')

export const isLanIp = (host) => IPV4.test(host) && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(host)

/** The host for links to published ports. pageHost is how the panel was opened: an IP is
 *  the server's for sure; a domain may lead to a proxy that only knows its own ports, so
 *  the remembered address is used there. */
export const portHost = (pageHost, saved) => (isIp(pageHost) ? pageHost : saved || pageHost)

/** Completes an address typed without http(s)://. Domains get https (they sit behind a
 *  proxy), IPs and plain host names http. Links with a scheme and paths stay as they are. */
export function completeUrl(text) {
  const s = text.trim()
  if (!s || s.startsWith('/') || /^[a-z][a-z0-9+.-]*:\/\//i.test(s) || /^[a-z][a-z0-9+-]*:(?!\d)/i.test(s)) return s
  const host = s.split(/[/:?#]/)[0]
  return `${host.includes('.') && !IPV4.test(host) ? 'https' : 'http'}://${s}`
}

/** A web address from the optional domain field: '' when empty, null when it is not one. */
export function domainUrl(text) {
  const s = completeUrl(text)
  if (!s) return ''
  if (/\s/.test(s)) return null
  try {
    const u = new URL(s)
    return /^https?:$/.test(u.protocol) && u.hostname ? s : null
  } catch {
    return null
  }
}

/** What was typed as the server address, without scheme, port and path; null = not a host. */
export function cleanHost(text) {
  const s = text.trim().replace(/^[a-z]+:\/\//i, '').replace(/[/?#].*$/, '').replace(/:\d+$/, '')
  return !s || /^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/i.test(s) ? s : null
}
