// Pure helpers of the text editor.

// Files that open as text. Others can still be opened with "Open as Text".
export const TEXT_EXT = 'txt text log md markdown json jsonc json5 jsonl ndjson xml yml yaml toml ini conf cnf cfg config env properties '
  + 'csv tsv sql sh bash zsh fish bat cmd ps1 psm1 js mjs cjs jsx ts tsx vue py rb php pl lua go rs java kt c h cc cpp hpp cs swift dart '
  + 'css scss less html htm srt ass ssa vtt lrc nfo m3u m3u8 list rules service timer socket tf gradle diff patch tex rst '
  + 'gitignore gitattributes dockerignore editorconfig npmrc bashrc profile'
const BY_EXT = new Set(TEXT_EXT.split(' '))
const BY_NAME = /^(\.env(\..+)?|(dockerfile|containerfile|makefile|caddyfile|license|readme|changelog)(\..+)?|.+\.log\.\d+)$/i

export const isText = (name) => BY_NAME.test(name) || BY_EXT.has(name.slice(name.lastIndexOf('.') + 1).toLowerCase()) && name.includes('.')

// Reading texts have long lines: they wrap. Code and settings keep their lines.
export const wrapsByDefault = (name) => /(\.(txt|text|md|markdown|srt|vtt|lrc|nfo|tex|rst)|^(readme|license|changelog))$/i.test(name)

export function countLines(s) {
  let n = 1
  for (let i = s.indexOf('\n'); i >= 0; i = s.indexOf('\n', i + 1)) n++
  return n
}

// What Tab inserts: a tab where the file already indents with tabs (a Makefile needs them).
export const indentUnit = (s) => (/^\t/m.test(s) ? '\t' : '  ')

// Tab / Shift+Tab. Returns the range to replace, the new text and the selection after it,
// or null when nothing changes.
export function indent(value, start, end, unit, back) {
  if (!back && !value.slice(start, end).includes('\n')) {
    return { from: start, to: end, text: unit, start: start + unit.length, end: start + unit.length }
  }
  const from = value.lastIndexOf('\n', start - 1) + 1
  const lastChar = end > start && value[end - 1] === '\n' ? end - 1 : end // a line only touched at its start is left out
  const next = value.indexOf('\n', lastChar)
  const to = next < 0 ? value.length : next
  const old = value.slice(from, to).split('\n')
  const lines = old.map((l) => {
    if (!back) return l ? unit + l : l
    return l.startsWith('\t') ? l.slice(1) : l.replace(new RegExp(`^ {1,${unit === '\t' ? 4 : unit.length}}`), '')
  })
  const text = lines.join('\n')
  if (text === value.slice(from, to)) return null
  const first = lines[0].length - old[0].length
  const total = text.length - (to - from)
  return { from, to, text, start: Math.max(from, start + first), end: Math.max(from, end + total) }
}
