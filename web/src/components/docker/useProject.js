import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { apiFetch } from '../../lib/api'
import { confirmYaml } from '../../lib/composeCheck'
import { confirmDialog } from '../../lib/confirm'
import { toast } from '../../lib/toast'
import { useLiveStats } from './liveStats'
import {
  view, loadData, containersOf, checkPending, pendingOf, setLeaveGuard, clearLeaveGuard, updatesOf,
} from './useDocker'

export const PROJECT_TABS = [
  { key: 'info', label: 'Info' },
  { key: 'yaml', label: 'YAML' },
  { key: 'env', label: '.env' },
  { key: 'terminal', label: 'Terminal' },
  { key: 'logs', label: 'Logs' },
]

// Unsaved YAML while the page changes between the desktop and the phone layout.
let kept = null

/** Everything behind a project page, for both layouts. project and active are getters. */
export function useProject(project, active) {
  const p = computed(project)
  const running = computed(() => (p.value.running || 0) > 0)
  const members = computed(() => containersOf(p.value))
  const logSources = computed(() => members.value.map((c) => ({ id: c.id, label: c.composeService || c.name })))
  const runningMembers = computed(() => members.value.filter((c) => c.state === 'running'))
  const changed = computed(() => pendingOf(p.value))
  const updates = computed(() => updatesOf(p.value))

  // ---- YAML editing ----
  const yaml = ref('')
  const yamlError = ref('')
  const yamlLoading = ref(false)
  const editing = ref(false)
  const draft = ref('')
  const saving = ref(false)
  const editorRef = ref(null) // CodeArea
  const envRef = ref(null) // EnvEditor
  const dirty = computed(() => editing.value && draft.value !== yaml.value)

  if (kept && kept.dir === p.value.dir) {
    yaml.value = kept.yaml
    draft.value = kept.draft
    editing.value = true
  }
  kept = null

  async function confirmDiscard() {
    if (envRef.value && !(await envRef.value.confirmLeave())) return false
    if (!dirty.value) return true
    const ok = await confirmDialog({
      title: 'Discard changes?',
      message: 'Your edits to the compose file have not been saved.',
      confirmText: 'Discard',
      danger: true,
    })
    if (ok) editing.value = false
    return ok
  }

  setLeaveGuard(confirmDiscard)
  onBeforeUnmount(() => {
    clearLeaveGuard(confirmDiscard)
    if (dirty.value) kept = { dir: p.value.dir, yaml: yaml.value, draft: draft.value }
  })

  const tab = computed({
    get: () => (PROJECT_TABS.some((t) => t.key === view.value?.tab) ? view.value.tab : 'info'),
    set: async (v) => {
      if (v === tab.value || !view.value) return
      if (!(await confirmDiscard())) return
      editing.value = false
      view.value = { ...view.value, tab: v }
    },
  })

  async function loadYaml() {
    if (!p.value.dir) return
    yamlLoading.value = true
    yamlError.value = ''
    try {
      const data = await apiFetch(`/api/docker/compose/file?dir=${encodeURIComponent(p.value.dir)}`)
      yaml.value = data.content || ''
    } catch (e) {
      yamlError.value = e.message
    } finally {
      yamlLoading.value = false
    }
  }

  watch(() => [tab.value, active(), p.value.dir], ([t, on]) => {
    if (t === 'yaml' && on && !editing.value) loadYaml()
  }, { immediate: true })

  async function startEdit() {
    draft.value = yaml.value
    editing.value = true
    await nextTick()
    editorRef.value?.el.focus()
  }

  function cancelEdit() {
    editing.value = false
  }

  async function saveYaml() {
    if (saving.value) return
    saving.value = true
    try {
      if (!(await confirmYaml({ dir: p.value.dir, content: draft.value, editor: editorRef.value?.el }))) return
      await apiFetch('/api/docker/compose/save', {
        method: 'POST',
        body: JSON.stringify({ dir: p.value.dir, filename: p.value.file, content: draft.value, mode: 'save' }),
      })
      yaml.value = draft.value
      editing.value = false
      await checkPending(p.value)
      if (running.value && changed.value.length) toast.success('Saved. Use ••• › Build to apply.')
      else toast.success('Compose file saved.')
      loadData()
    } catch (e) {
      toast.error(`Could not save: ${e.message}`)
    } finally {
      saving.value = false
    }
  }

  // .env saved: same follow-up as a YAML save (Build badge if it changes running services).
  async function onEnvSaved() {
    await checkPending(p.value)
    if (running.value && changed.value.length) toast.success('.env saved. Use ••• › Build to apply.')
    else toast.success('.env saved.')
  }

  function onEditorKey(e) {
    if (e.key === 'Tab') {
      e.preventDefault()
      const el = e.target
      const { selectionStart: a, selectionEnd: b } = el
      draft.value = draft.value.slice(0, a) + '  ' + draft.value.slice(b)
      nextTick(() => { el.selectionStart = el.selectionEnd = a + 2 })
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      saveYaml()
    }
  }

  // ---- unapplied YAML changes (badge on •••) ----
  const hashKey = computed(() => members.value.map((c) => c.id + ':' + (c.composeConfigHash || '')).join(','))
  watch(() => [active(), hashKey.value], ([on]) => { if (on) checkPending(p.value) }, { immediate: true })

  // ---- live usage per service ----
  const stats = useLiveStats(() => active() && tab.value === 'info' && running.value)
  const totals = computed(() => {
    let cpu = 0
    let mem = 0
    let has = false
    for (const c of members.value) {
      const st = stats.value[c.id]
      if (st) { has = true; cpu += st.cpuPercent || 0; mem += st.memUsage || 0 }
    }
    return { cpu, mem, has }
  })

  // ---- Terminal: which service to open a shell in ----
  const termId = ref('')
  watch(runningMembers, (list) => {
    if (!list.some((c) => c.id === termId.value)) termId.value = list[0]?.id || ''
  }, { immediate: true })

  return {
    p, running, members, logSources, runningMembers, changed, updates, stats, totals, tab, termId,
    yaml, yamlError, yamlLoading, editing, draft, saving, dirty, editorRef, envRef,
    startEdit, cancelEdit, saveYaml, onEditorKey, onEnvSaved,
  }
}
