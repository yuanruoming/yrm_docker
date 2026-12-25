<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import Icon from './Icon.vue'
import { about, checkForUpdate, loadAbout, update, versionLabel } from '../lib/about'
import { updateLabel } from '../lib/updateLabel'
import { selfUpdate } from './docker/useDocker'
import PanelSettings from './settings/PanelSettings.vue'

// Settings › About: who yrm_docker is, which version is running, what it is made of.
const emit = defineEmits(['refresh'])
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

onMounted(() => loadAbout(true))
// "Up to date" is only true for now; the next visit asks again.
onUnmounted(() => { if (!update.next?.available) update.next = null })

const updating = ref(false)

async function install() {
  updating.value = true
  try {
    await selfUpdate(update.next)
  } finally {
    updating.value = false
  }
}
</script>

<template>
  <div class="page about">
    <div class="ab-hero">
      <img class="ab-logo" src="/favicon.svg" alt="" />
      <h3>YRM Docker</h3>
      <p>Your home page and Docker panel,<br />in one small container.</p>
    </div>

    <div class="card ab-list">
      <div class="ab-row"><span class="ab-key">Version</span><span class="ab-val">{{ versionLabel(about) || '…' }}</span></div>
      <div class="ab-row">
        <span class="ab-key">Update</span>
        <span class="ab-val" :class="{ dim: !update.next, new: update.next?.available }">{{ updateLabel(update.next, about?.version) }}</span>
        <button v-if="update.next?.available" class="btn small primary ab-btn" :disabled="updating" @click="install">Update</button>
        <button v-else class="btn small ab-btn" :class="{ busy: update.checking }" :disabled="update.checking" @click="checkForUpdate">Check for Updates</button>
      </div>
      <PanelSettings class="ab-row" @restored="emit('refresh')" />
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
.about { align-items: center; justify-content: safe center; gap: 22px; overflow-y: auto; }
.ab-hero { display: flex; flex-direction: column; align-items: center; text-align: center; gap: 6px; }
.ab-logo { width: 64px; height: 64px; margin-bottom: 6px; filter: drop-shadow(0 8px 20px rgba(0, 0, 0, 0.35)); }
.ab-hero h3 { font-size: 20px; font-weight: 600; }
.ab-hero p { font-size: 13px; line-height: 1.5; color: var(--c-text-3); }
.ab-list { width: min(410px, 100%); padding: 4px 0; }
.ab-row { display: flex; align-items: center; gap: 12px; padding: 10px 16px; font-size: 13px; }
.ab-row + .ab-row { border-top: 1px solid var(--c-border); }
.ab-key { width: 76px; flex: none; color: var(--c-text-3); }
.ab-val { min-width: 0; color: var(--c-text); font-variant-numeric: tabular-nums; user-select: text; }
/* Same width for both buttons, and the row keeps its height. */
.ab-btn { width: 132px; justify-content: center; flex: none; margin: -4px 0 -4px auto; }
.ab-val.dim { color: var(--c-text-3); }
.ab-val.new { color: var(--c-accent-text); }
.ab-links { display: flex; gap: 18px; }
.ab-links a { display: inline-flex; align-items: center; gap: 5px; font-size: 13px; color: var(--c-accent-text); text-decoration: none; }
.ab-links a:hover { text-decoration: underline; }
.ab-credits { max-width: 380px; text-align: center; font-size: 11.5px; line-height: 1.8; color: var(--c-text-3); }
.ab-credits > span:first-child { margin-right: 5px; }
.ab-credits a { color: var(--c-text-2); text-decoration: none; }
.ab-credits a:hover { color: var(--c-text); }
.ab-dot { margin: 0 5px; }
.ab-copy { margin-top: 6px; }

.phone .about { justify-content: flex-start; padding-top: 14px; }
.phone .ab-list { width: 100%; }
.phone .ab-row { min-height: 54px; font-size: 15px; }
.phone .ab-btn { width: auto; min-width: 96px; margin: 0 0 0 auto; }
.phone .ab-links a { padding: 8px 0; font-size: 15px; }
</style>
