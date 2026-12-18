// Splits YAML into coloured pieces. It only has to look right: docker compose checks the file.

export const isYaml = (name) => /\.ya?ml$/i.test(name)

// Longer files are shown in one colour, so typing in them stays fast.
export const MAX_COLORED = 40_000

const SPACE = /\s/
const BLOCK = /^(?:[&!]\S*\s+)*[|>][-+\d]*\s*(?:#|$)/ // "key: |", the text follows on the next lines
const KEY = /^(?:"(?:[^"\\]|\\.)*"|'(?:[^']|'')*'|[^\s#"'[\]{},&*!|>%@`-][^#]*?|[^\s#"'[\]{},](?:[^#]|\S#)*?)(?=\s*:(?:\s|$))/
const FLOW_KEY = /^(?:"(?:[^"\\]|\\.)*"|'(?:[^']|'')*'|[^\s#"'[\]{},:]+)(?=\s*:(?:\s|$))/

// Where a quoted text ends (after its closing quote), or -1 when it goes on in the next line.
function closing(line, from, quote) {
  for (let i = from; i < line.length; i++) {
    if (quote === '"' && line[i] === '\\') i++
    else if (line[i] === quote) {
      if (quote === "'" && line[i + 1] === "'") i++
      else return i + 1
    }
  }
  return -1
}

/**
 * @param {string} text
 * @returns {[type: ''|'key'|'value'|'comment', text: string][]} joined, the pieces are the text again
 */
export function yamlTokens(text) {
  const out = []
  const push = (type, s) => {
    if (!s) return
    const last = out[out.length - 1]
    if (last && last[0] === type) last[1] += s
    else out.push([type, s])
  }

  let block = -1 // column of the key or dash that owns the current | or > text
  let quote = '' // inside a quoted text that started on an earlier line
  let depth = 0 // inside [ ] or { }

  const lines = text.split('\n')
  lines.forEach((line, n) => {
    if (n) push('', '\n')
    let i = 0

    if (block >= 0) {
      const indent = line.search(/\S/)
      if (indent < 0 || indent > block) return push('value', line)
      block = -1
    }

    if (quote) {
      const end = closing(line, 0, quote)
      if (end < 0) return push('value', line)
      push('value', line.slice(0, end))
      quote = ''
      i = end
    } else if (!depth) {
      // "  - - key:" : indentation, dashes, then maybe a key
      const lead = line.match(/^\s*(?:-(?=\s|$)\s*)*/)[0]
      push('', lead)
      i = lead.length
      let column = Math.max(0, lead.lastIndexOf('-'))
      const key = line.slice(i).match(KEY)
      if (key) {
        column = i
        push('key', key[0])
        i += key[0].length
        const colon = line.slice(i).match(/^\s*:\s*/)[0]
        push('', colon)
        i += colon.length
      }
      if (BLOCK.test(line.slice(i))) block = column
    }

    let start = true // at the first character of a value
    while (i < line.length) {
      const c = line[i]
      if (SPACE.test(c)) {
        push('', c)
        i++
      } else if (c === '#' && (i === 0 || SPACE.test(line[i - 1]))) {
        push('comment', line.slice(i))
        return
      } else if ((start || depth) && (c === '"' || c === "'")) {
        const key = depth && line.slice(i).match(FLOW_KEY)
        const end = closing(line, i + 1, c)
        push(key ? 'key' : 'value', line.slice(i, end < 0 ? undefined : end))
        if (end < 0) {
          quote = c
          return
        }
        i = end
        start = false
      } else if ((start || depth) && (c === '[' || c === '{')) {
        depth++
        push('', c)
        i++
      } else if (depth && (c === ']' || c === '}')) {
        depth--
        push('', c)
        i++
      } else if (depth && (c === ',' || c === ':')) {
        push('', c)
        i++
      } else {
        const rest = line.slice(i)
        const key = depth && rest.match(FLOW_KEY)
        // ${VAR} keeps its braces, also inside { }
        const word = key ? key[0] : rest.match(depth ? /^(?:\$\{[^}]*\}|:(?=\S)|[^\s,[\]{}:])+/ : /^\S+/)?.[0] || c
        push(key ? 'key' : 'value', word)
        i += word.length
        start = /^[&!]/.test(word) // after an anchor or tag, the value is still to come
      }
    }
  })
  return out
}

const NUMBER = /^(?:true|false|null|~|-?\d+(?:\.\d+)?)$/
const VARIABLE = /(\$\$|\$\{(?:[^{}]|\{[^{}]{0,200}\}){0,400}\}|\$[A-Za-z_]\w*)/ // $$ is a plain dollar sign

/** yamlTokens, with the numbers and ${VARIABLES} inside the values picked out. */
export function yamlColors(text) {
  const tokens = yamlTokens(text)
  // "4 items" is text: a number stands alone between its neighbours.
  const joined = (space, other) => tokens[space]?.[0] === '' && /^[ \t]+$/.test(tokens[space][1]) && tokens[other]?.[0] === 'value'
  return tokens.flatMap((token, i) => {
    const [type, s] = token
    if (type !== 'value') return [token]
    if (NUMBER.test(s)) return [joined(i - 1, i - 2) || joined(i + 1, i + 2) ? token : ['number', s]]
    if (!s.includes('$')) return [token]
    return s.split(VARIABLE).filter(Boolean).map((part) => [part[0] === '$' && part.length > 1 && part !== '$$' && VARIABLE.test(part) ? 'var' : 'value', part])
  })
}
