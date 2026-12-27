// .env parsing for the Compose ".env" tab. Comments, blank lines and untouched
// entries are written back exactly as they were; only edited values are re-quoted.

const KV_RE = /^\s*(?:export\s+)?([^=\s#]+)\s*=(.*)$/

export const KEY_RE = /^[A-Za-z_][A-Za-z0-9_]*$/

let seq = 0
const nextId = () => ++seq

function unquote(raw) {
  const v = raw.trim()
  if (v.length >= 2 && v[0] === '"' && v[v.length - 1] === '"') {
    return v.slice(1, -1).replace(/\\(["\\])/g, '$1').replace(/\\n/g, '\n')
  }
  if (v.length >= 2 && v[0] === "'" && v[v.length - 1] === "'") return v.slice(1, -1)
  // Unquoted: an inline comment starts at " #".
  return v.replace(/\s+#.*$/, '')
}

function quote(value) {
  if (/^[A-Za-z0-9_./:@,+=%-]*$/.test(value)) return value
  if (!value.includes("'") && !value.includes('\n')) return `'${value}'`
  return `"${value.replace(/\\/g, '\\\\').replace(/"/g, '\\"').replace(/\n/g, '\\n')}"`
}

// text → [{ id, kind: 'kv', key, value, orig } | { id, kind: 'raw', text }]
export function parseEnv(text) {
  const lines = (text || '').replace(/\r\n/g, '\n').split('\n')
  if (lines.length && lines[lines.length - 1] === '') lines.pop()
  return lines.map((line) => {
    const m = KV_RE.exec(line)
    if (!m || line.trim().startsWith('#')) return { id: nextId(), kind: 'raw', text: line }
    const value = unquote(m[2])
    return { id: nextId(), kind: 'kv', key: m[1], value, orig: { key: m[1], value, line } }
  })
}

export function serializeEnv(items) {
  const out = items.map((it) => {
    if (it.kind === 'raw') return it.text
    if (it.orig && it.orig.key === it.key && it.orig.value === it.value) return it.orig.line
    return `${it.key}=${quote(it.value)}`
  })
  return out.length ? out.join('\n') + '\n' : ''
}

// Line endings and the final newline are normalized by serializeEnv (and by the textarea),
// so a difference there is not an edit.
export function sameEnv(a, b) {
  const norm = (s) => (s || '').replace(/\r\n/g, '\n').replace(/\n$/, '')
  return norm(a) === norm(b)
}

export function newEntry(key = '', value = '') {
  return { id: nextId(), kind: 'kv', key, value, orig: null }
}

// Variables the compose file interpolates: ${VAR}, ${VAR:-default}, ${VAR-default}, $VAR.
// Returns Map(name → default value or '').
export function yamlVariables(yaml) {
  const out = new Map()
  const text = (yaml || '').replace(/\$\$/g, '') // "$$" is a literal dollar sign
  const re = /\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?+])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)/g
  let m
  while ((m = re.exec(text))) {
    const name = m[1] || m[4]
    const def = m[2] === '-' || m[2] === ':-' ? (m[3] || '') : ''
    if (!out.has(name) || (!out.get(name) && def)) out.set(name, def)
  }
  return out
}

// `env_file: .env` passes every variable to the container, so none of them is "unused".
export function yamlUsesEnvFile(yaml) {
  return /env_file\s*:[\s\S]{0,200}?(^|[\s"'\-[,])\.env(["'\s,\]]|$)/m.test(yaml || '')
}

// Values worth suggesting for common variables.
export function suggestedValue(key, yamlDefault = '') {
  if (yamlDefault) return yamlDefault
  if (key === 'TZ') {
    try { return Intl.DateTimeFormat().resolvedOptions().timeZone || '' } catch { return '' }
  }
  if (key === 'PUID' || key === 'PGID') return '1000'
  return ''
}

export function isSecretKey(key) {
  return /PASS|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL/i.test(key || '')
}
