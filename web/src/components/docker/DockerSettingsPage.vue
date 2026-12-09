<script setup>
import { defaultComposeRoot, dockerHostInput, stackRoots, saveDockerSettings, showRootPicker } from './useDocker'

function setHost(v) {
  dockerHostInput.value = v
}

function browse() {
  showRootPicker.value = true
}
</script>

<template>
  <div class="settings-page">
    <div class="panel cfg-card">
      <h3>Docker Source</h3>
      <div class="row">
        <input :value="dockerHostInput" class="text-in" placeholder="unix:///var/run/docker.sock" @input="setHost($event.target.value)" />
        <button class="btn primary" @click="saveDockerSettings()">Save</button>
      </div>
    </div>

    <div class="panel cfg-card">
      <h3>Default Compose Directory</h3>
      <p class="cfg-desc">Mounted stack roots: <code>{{ stackRoots.join(', ') }}</code></p>
      <div class="row">
        <input :value="defaultComposeRoot" class="text-in" readonly />
        <button class="btn" @click="browse">Browse</button>
      </div>
    </div>
  </div>
</template>
