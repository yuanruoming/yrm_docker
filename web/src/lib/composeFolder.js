// The folder New Compose suggests for a compose file.

// The service in the empty form: not a name anyone chose.
export const PLACEHOLDER = 'app'

const clean = (s) => s.toLowerCase().replace(/[^a-z0-9_-]/g, '').replace(/^[_-]+/, '')

function projectName(text) {
  const m = /^name[ \t]*:[ \t]*(?:"([^"\n]*)"|'([^'\n]*)'|([^\r\n]*?))[ \t]*(?:[ \t]#.*)?\r?$/m.exec(text)
  const name = m ? m[1] ?? m[2] ?? m[3] : ''
  return /[$#]/.test(name) ? '' : clean(name) // ${VAR} is only known once .env is
}

function firstService(text) {
  let inServices = false
  for (const line of text.split(/\r?\n/)) {
    if (/^services\s*:/.test(line)) {
      inServices = true
    } else if (inServices) {
      if (/^[^\s#]/.test(line)) break
      const m = /^\s{1,8}["']?([a-zA-Z0-9_.-]+)["']?\s*:/.exec(line)
      if (m) return clean(m[1])
    }
  }
  return ''
}

/** A typed folder the way the server writes it. */
export const cleanDir = (text) => text.trim().replace(/\/{2,}/g, '/').replace(/(.)\/$/, '$1')

/** The project's own name when the file sets one, else its first service; '' without either. */
export const folderName = (text) => projectName(text) || firstService(text)
