<script setup>
// A <textarea> that can show YAML in colour: its own text is transparent and the coloured
// text lies exactly behind it. Typing, undo and selection stay the browser's own.
import { computed, nextTick, onMounted, onUnmounted, ref, useAttrs, watch } from 'vue'
import YamlText from './YamlText'
import { MAX_COLORED } from '../lib/yaml'

defineOptions({ inheritAttrs: false })
const props = defineProps({ modelValue: { type: String, default: '' }, yaml: Boolean })
const emit = defineEmits(['update:modelValue'])

// Class and style belong to the box, everything else to the textarea.
const attrs = useAttrs()
const inner = computed(() => {
  const { class: _class, style: _style, ...rest } = attrs
  return rest
})

const el = ref(null)
const clip = ref(null)
const colored = computed(() => props.yaml && props.modelValue.length <= MAX_COLORED)

// The visible part without the scroll bars, so long lines wrap at the same place.
function sync() {
  if (!clip.value || !el.value) return
  const { clientWidth, clientHeight, scrollTop, scrollLeft } = el.value
  Object.assign(clip.value.style, { width: `${clientWidth}px`, height: `${clientHeight}px` })
  clip.value.firstElementChild.style.transform = `translate(${-scrollLeft}px, ${-scrollTop}px)`
}
watch([() => props.modelValue, colored], () => nextTick(sync))

const resized = new ResizeObserver(sync)
onMounted(() => {
  resized.observe(el.value)
  sync()
})
onUnmounted(() => resized.disconnect())

defineExpose({ el, sync })
</script>

<template>
  <div class="ca" :class="[attrs.class, { colored }]" :style="attrs.style">
    <div v-if="colored" ref="clip" class="ca-clip" aria-hidden="true"><pre><YamlText :text="modelValue" /></pre></div>
    <!-- Not v-model: it waits for an input method to finish, and the text would be invisible until then. -->
    <textarea ref="el" :value="modelValue" spellcheck="false" autocomplete="off" @input="emit('update:modelValue', $event.target.value)" @scroll="sync" v-bind="inner"></textarea>
  </div>
</template>

<style scoped>
.ca.ca { position: relative; overflow: hidden; font-variant-ligatures: none; }
.ca-clip { position: absolute; top: 0; left: 0; overflow: hidden; padding: inherit; pointer-events: none; }
.ca-clip pre, textarea {
  margin: 0;
  font: inherit;
  font-variant-ligatures: inherit;
  letter-spacing: inherit;
  tab-size: inherit;
  white-space: inherit;
  overflow-wrap: break-word;
}
.ca-clip pre { -webkit-user-select: none; user-select: none; }
textarea {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  padding: inherit;
  overflow: auto;
  border: none;
  border-radius: 0;
  outline: none;
  resize: none;
  background: none;
  color: inherit;
}
.colored textarea { color: transparent; caret-color: #e2e8f0; }
.colored textarea::selection { color: transparent; background: rgba(96, 165, 250, 0.35); }
</style>
