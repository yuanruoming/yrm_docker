<script setup>
import { computed } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import { openContextMenu } from '../../lib/menu'
import { images, formatBytes, removeImage, imageCheck, pullImageUpdate, timeAgo } from './useDocker'

const props = defineProps({ query: { type: String, default: '' } })

const filtered = computed(() => {
  const q = props.query.trim().toLowerCase()
  if (!q) return images.value
  return images.value.filter((img) =>
    img.repoTags.some((t) => t.toLowerCase().includes(q)) || img.shortId.toLowerCase().includes(q)
  )
})

const availableCount = computed(() => images.value.filter((img) => img.update === 'available').length)

function imageMenu(img) {
  return [
    img.update === 'available' && { label: 'Pull Update', icon: 'pull', action: () => pullImageUpdate(img) },
    img.update === 'available' && { sep: true },
    { label: 'Delete', icon: 'trash', danger: true, action: () => removeImage(img) },
  ]
}
</script>

<template>
  <div class="ct-page">
    <div class="img-status">
      <template v-if="imageCheck.checking">Checking for updates…</template>
      <template v-else-if="imageCheck.lastChecked">
        Last checked {{ timeAgo(imageCheck.lastChecked) }}
        <template v-if="availableCount"> · <b>{{ availableCount }} update{{ availableCount === 1 ? '' : 's' }} available</b></template>
      </template>
      <template v-else>Not checked for updates yet</template>
    </div>
    <div class="card-list">
      <div v-for="img in filtered" :key="img.id" class="item-card" @contextmenu="openContextMenu($event, imageMenu(img))">
        <div class="item-main static">
          <div class="item-icon"><Icon name="images" :size="17" /></div>
          <div class="c-meta">
            <div class="c-title">
              <span class="c-name">{{ img.repoTags[0] }}</span>
              <span v-if="img.containers > 0" class="pill running"><i></i>In use</span>
              <span v-else class="pill stopped">Unused</span>
              <span v-if="img.update === 'available'" class="pill update">Update available</span>
              <span v-else-if="img.update === 'failed'" class="pill stopped" :title="img.updateError">Check failed</span>
            </div>
            <div class="c-sub">
              {{ img.shortId }} · {{ formatBytes(img.size) }}<template v-if="img.lastUpdated"> · Updated {{ timeAgo(img.lastUpdated) }}</template><template v-else-if="img.update === 'local'"> · Built locally</template>
            </div>
          </div>
          <div class="item-actions">
            <ActionMenu :items="imageMenu(img)" />
          </div>
        </div>
      </div>
      <div v-if="!filtered.length" class="empty-ok">No local images.</div>
    </div>
  </div>
</template>
