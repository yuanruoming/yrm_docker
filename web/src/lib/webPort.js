// Container ports that are databases / brokers, not web pages.
const NON_WEB_PORTS = new Set([
  1433, 1521, 1883, 2181, 3306, 5432, 5672, 5984, 6379, 8086, 9042, 9092, 9200, 9300, 11211, 27017, 33060,
])

// First published TCP port that looks like a web page, or ''.
export function webPort(c) {
  for (const p of c.ports || []) {
    const m = /^(\d+)→(\d+)\/tcp$/.exec(p)
    if (!m) continue
    if (NON_WEB_PORTS.has(Number(m[1])) || NON_WEB_PORTS.has(Number(m[2]))) continue
    return m[1]
  }
  return ''
}

// Same for a port that is only open inside Docker, where a reverse proxy can reach it.
function innerWebPort(c) {
  for (const p of c.ports || []) {
    const m = /^(\d+)\/tcp$/.exec(p)
    if (m && !NON_WEB_PORTS.has(Number(m[1]))) return m[1]
  }
  return ''
}

// The containers a domain could belong to, as [{ container, port }]. Published web ports
// win; without any, the ones a proxy could reach; without those, every container.
export function domainCandidates(list) {
  for (const portOf of [webPort, innerWebPort]) {
    const found = list.map((container) => ({ container, port: portOf(container) })).filter((x) => x.port)
    if (found.length) return found
  }
  return list.map((container) => ({ container, port: '' }))
}
