<script setup>
// Everything the phone shows instead of the desktop: Home, Docker and the bottom bar.
// App.vue loads it on demand, so a desktop never downloads it.
import { ref, watch } from 'vue'
import DockerDialogs from '../docker/DockerDialogs.vue'
import PhoneBar from './PhoneBar.vue'
import PhoneDocker from './PhoneDocker.vue'
import PhoneHome from './PhoneHome.vue'
import '../docker/docker.css'
import './phone-ui.css'
import { useLiveStats } from '../docker/liveStats'
import { closeDetail, mayLeave, useDockerData, view } from '../docker/useDocker'

const props = defineProps({
  tab: { type: String, required: true }, // home | docker | files | settings
  title: { type: String, default: '' },
  apps: { type: Array, default: () => [] },
  statusOf: { type: Function, required: true },
})
const emit = defineEmits(['go', 'launch', 'app-context'])

const usesDocker = () => props.tab === 'home' || props.tab === 'docker'
useDockerData(usesDocker)
useLiveStats(usesDocker)

const page = ref('compose') // the Docker page behind the detail pages

// Back goes to the page before, whichever way it was reached.
let trail = []
let fromHome = false
let goingBack = false
watch(view, (next, old) => {
  if (!next) {
    trail = []
    fromHome = false
  } else if (props.tab === 'home') {
    trail = []
    fromHome = true
    emit('go', 'docker')
  } else if (old && !goingBack) trail.push(old)
}, { flush: 'sync' })

async function back() {
  if (!view.value) return emit('go', 'home')
  if (!(await mayLeave())) return
  const home = fromHome && !trail.length
  goingBack = true
  view.value = trail.pop() || null
  goingBack = false
  if (home) emit('go', 'home')
}

// Tapping the open tab again leaves its detail page.
function go(name) {
  if (name !== props.tab) emit('go', name)
  else if (name === 'docker') closeDetail()
}

async function goPage(key) {
  if (!(await closeDetail())) return
  page.value = key
  emit('go', 'docker')
}
</script>

<template>
  <PhoneHome
    v-show="tab === 'home'"
    :active="tab === 'home'"
    :title="title"
    :apps="apps"
    :status-of="statusOf"
    @page="goPage"
    @launch="emit('launch', $event)"
    @app-context="(ev, app) => emit('app-context', ev, app)"
  />
  <PhoneDocker v-show="tab === 'docker'" v-model:page="page" :active="tab === 'docker'" @back="back" />
  <PhoneBar :active="tab" @go="go" />
  <DockerDialogs />
</template>
