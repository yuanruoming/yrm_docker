<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import Icon from './Icon.vue'
import { about, loadAbout } from '../lib/about'

// Settings › About: who yrm_docker is, which build is running, what it is made of.
const REPO = 'https://github.com/yuanruoming/yrm_docker'
const LINKS = [
  { label: 'GitHub', href: REPO },
  { label: 'Releases', href: `${REPO}/releases` },
  { label: 'Image', href: `${REPO}/pkgs/container/yrm_docker` },
]
const CREDITS = [
  { label: 'Vue', href: 'https://vuejs.org' },
  { label: 'xterm.js', href: 'https://xtermjs.org' },
  { label: 'Go', href: 'https://go.dev' },
  { label: 'chi', href: 'https://github.com/go-chi/chi' },
  { label: 'SQLite', href: 'https://gitlab.com/cznic/sqlite' },
  { label: 'Dashboard Icons', href: 'https://github.com/homarr-labs/dashboard-icons' },
]

const now = ref(Date.now())
let timer = 0
onMounted(() => {
  loadAbout(true)
  timer = setInterval(() => { now.value = Date.now() }, 30000)
})
onUnmounted(() => clearInterval(timer))

const build = computed(() => {
  const v = about.value
  if (!v) return ''
  if (!v.commit && !v.date) return 'Local build'
  const parts = []
  if (v.commit) parts.push(v.commit)
  if (v.date) {
    const d = new Date(v.date)
    if (!Number.isNaN(d.getTime())) parts.push(d.toLocaleDateString('en-US', { year: 'numeric', month: 'short', day: 'numeric' }))
  }
  return parts.join(' · ')
})

const uptime = computed(() => {
  const v = about.value
  if (!v?.started) return ''
  const min = Math.max(0, Math.floor((now.value / 1000 - v.started) / 60))
  const d = Math.floor(min / 1440)
  const h = Math.floor((min % 1440) / 60)
  const m = min % 60
  if (d) return `${d} day${d === 1 ? '' : 's'}${h ? `, ${h} hour${h === 1 ? '' : 's'}` : ''}`
  if (h) return `${h} hour${h === 1 ? '' : 's'}${m ? `, ${m} min` : ''}`
  return m ? `${m} min` : 'Just started'
})
</script>

<template>
  <div class="page about">
    <div class="ab-hero">
      <img class="ab-logo" src="/favicon.svg" alt="" />
      <h3>YRM Docker</h3>
      <p>Your home page and Docker panel,<br />in one small container.</p>
    </div>

    <div class="card ab-list">
      <div class="ab-row"><span class="ab-key">Version</span><span class="ab-val">{{ about?.version || '…' }}</span></div>
      <div class="ab-row"><span class="ab-key">Build</span><span class="ab-val">{{ build || '…' }}</span></div>
      <div class="ab-row"><span class="ab-key">Running</span><span class="ab-val">{{ uptime || '…' }}</span></div>
    </div>

    <div class="ab-links">
      <a v-for="l in LINKS" :key="l.label" :href="l.href" target="_blank" rel="noopener">{{ l.label }}<Icon name="link" :size="11" /></a>
    </div>

    <div class="ab-credits">
      <span>Built with</span>
      <template v-for="(c, i) in CREDITS" :key="c.label">
        <a :href="c.href" target="_blank" rel="noopener">{{ c.label }}</a><span v-if="i < CREDITS.length - 1" class="ab-dot">·</span>
      </template>
      <div class="ab-copy">© YRM</div>
    </div>
  </div>
</template>

<style scoped>
.about { align-items: center; justify-content: center; gap: 22px; overflow-y: auto; }
.ab-hero { display: flex; flex-direction: column; align-items: center; text-align: center; gap: 6px; }
.ab-logo { width: 64px; height: 64px; margin-bottom: 6px; filter: drop-shadow(0 8px 20px rgba(0, 0, 0, 0.35)); }
.ab-hero h3 { font-size: 20px; font-weight: 600; }
.ab-hero p { font-size: 13px; line-height: 1.5; color: var(--c-text-3); }
.ab-list { width: min(380px, 100%); padding: 4px 0; }
.ab-row { display: flex; align-items: center; gap: 12px; padding: 10px 16px; font-size: 13px; }
.ab-row + .ab-row { border-top: 1px solid var(--c-border); }
.ab-key { width: 76px; flex: none; color: var(--c-text-3); }
.ab-val { min-width: 0; color: var(--c-text); font-variant-numeric: tabular-nums; user-select: text; }
.ab-links { display: flex; gap: 18px; }
.ab-links a { display: inline-flex; align-items: center; gap: 5px; font-size: 13px; color: var(--c-accent-text); text-decoration: none; }
.ab-links a:hover { text-decoration: underline; }
.ab-credits { max-width: 380px; text-align: center; font-size: 11.5px; line-height: 1.8; color: var(--c-text-3); }
.ab-credits > span:first-child { margin-right: 5px; }
.ab-credits a { color: var(--c-text-2); text-decoration: none; }
.ab-credits a:hover { color: var(--c-text); }
.ab-dot { margin: 0 5px; }
.ab-copy { margin-top: 6px; }
</style>
