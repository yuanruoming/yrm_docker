<script setup>
// Time of day as 'HH:MM': an hour, then minutes in steps of five.
import PopField from './PopField.vue'

const time = defineModel({ type: String, required: true })

const pad = (n) => String(n).padStart(2, '0')
const PARTS = [
  { name: 'Hour', values: Array.from({ length: 24 }, (_, i) => pad(i)) },
  { name: 'Minute', values: Array.from({ length: 12 }, (_, i) => pad(i * 5)) },
]

function pick(part, value, close) {
  const now = time.value.split(':')
  now[part] = value
  time.value = now.join(':')
  if (part === 1) close()
}
</script>

<template>
  <PopField v-slot="{ close }" label="Time" :text="time" icon="clock">
    <template v-for="(part, i) in PARTS" :key="part.name">
      <div class="tp-name">{{ part.name }}</div>
      <div class="pop-grid">
        <button v-for="v in part.values" :key="v" type="button" :class="{ on: time.split(':')[i] === v }" :aria-label="`${part.name} ${v}`" @click="pick(i, v, close)">{{ v }}</button>
      </div>
    </template>
  </PopField>
</template>

<style scoped>
.tp-name { margin: 2px 0 5px 4px; font-size: var(--fs-xs); color: var(--c-text-3); }
.pop-grid + .tp-name { margin-top: 10px; }
.pop-grid { grid-template-columns: repeat(6, 36px); }
.large .pop-grid { grid-template-columns: repeat(6, 48px); }
</style>
