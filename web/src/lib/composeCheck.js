import { apiFetch } from './api'
import { confirmDialog } from './confirm'

/**
 * Checks unsaved YAML with docker compose. Resolves true when it may be saved: it is
 * fine, the check itself could not run, or the user chose to save it anyway.
 * @param {{dir: string, content: string, env?: string, editor?: HTMLTextAreaElement, reveal?: () => any, note?: string}} opts
 * reveal makes the editor visible before the line is selected.
 */
export async function confirmYaml({ dir, content, env = '', editor, reveal, note = '' }) {
  let problem
  try {
    ({ problem } = await apiFetch('/api/docker/compose/check', { method: 'POST', body: JSON.stringify({ dir, content, env }) }))
  } catch {
    return true // saving reports its own errors
  }
  if (!problem) return true
  const where = problem.line ? `Near line ${problem.line}: ` : ''
  const anyway = await confirmDialog({
    title: 'This compose file has an error',
    message: [where + problem.message, note].filter(Boolean).join('\n\n'),
    cancelText: 'Keep Editing',
    confirmText: 'Save Anyway',
    danger: true,
  })
  if (anyway) return true
  await reveal?.()
  if (editor && problem.line) selectLine(editor, content, problem.line)
  return false
}

function selectLine(el, content, line) {
  const lines = content.split('\n')
  const start = lines.slice(0, line - 1).join('\n').length + (line > 1 ? 1 : 0)
  el.focus()
  el.setSelectionRange(start, start + (lines[line - 1] || '').length)
  const height = parseFloat(getComputedStyle(el).lineHeight)
  el.scrollTop = Math.max(0, (line - 1) * height - el.clientHeight / 2)
}
