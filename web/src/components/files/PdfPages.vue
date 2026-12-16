<script setup>
// The pages of one PDF, for reading only: scroll, Ctrl + wheel to zoom, select text.
// Only the pages around the visible ones are loaded and drawn.
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { mediaUrl } from '../../lib/files'
import { autoScale, clampScale, loadPdfjs } from '../../lib/pdf'

const props = defineProps({ item: { type: Object, required: true } })
const emit = defineEmits(['page', 'failed'])

// In development Vite serves the package itself; the build copies these folders.
const ASSETS = import.meta.env.DEV ? '/node_modules/pdfjs-dist/' : '/pdfjs/'

const box = ref(null)
const pages = ref(null)
const ready = ref(false)
let viewer = null
let task = null
let closed = false
let zoomed = false // by hand: the window size no longer changes the scale
let pageWidth = 0

function fit() {
  if (!viewer?.pdfDocument || zoomed) return
  const scale = autoScale(box.value.clientWidth, pageWidth)
  // While the window changes size the pages are only stretched, and drawn again at the end.
  if (ready.value) viewer.updateScale({ scaleFactor: scale / viewer.currentScale, drawingDelay: 200 })
  else viewer.currentScale = scale
}
const observer = new ResizeObserver(fit)

onMounted(async () => {
  try {
    const { lib, view } = await loadPdfjs()
    if (closed) return
    task = lib.getDocument({
      url: mediaUrl(props.item),
      disableAutoFetch: true,
      disableStream: true,
      cMapUrl: `${ASSETS}cmaps/`,
      standardFontDataUrl: `${ASSETS}standard_fonts/`,
      wasmUrl: `${ASSETS}wasm/`,
      useWasm: false, // the page policy does not allow WebAssembly
      disableWorkerRendering: true,
    })
    const doc = await task.promise
    const first = await doc.getPage(1)
    if (closed) return
    pageWidth = first.getViewport({ scale: lib.PixelsPerInch.PDF_TO_CSS_UNITS }).width

    const eventBus = new view.EventBus()
    const linkService = new view.PDFLinkService({ eventBus, externalLinkTarget: view.LinkTarget.BLANK, ignoreDestinationZoom: true })
    viewer = new view.PDFViewer({
      container: box.value,
      viewer: pages.value,
      eventBus,
      linkService,
      annotationMode: lib.AnnotationMode.ENABLE,
      annotationEditorMode: lib.AnnotationEditorType.DISABLE,
      removePageBorders: true,
    })
    linkService.setViewer(viewer)
    eventBus.on('pagesinit', () => {
      fit()
      box.value.scrollTop = 0 // fit() scrolls to the page itself, past the space above it
      ready.value = true
      emit('page', { page: 1, count: doc.numPages })
      box.value.focus({ preventScroll: true })
      observer.observe(box.value)
    })
    eventBus.on('pagechanging', (e) => emit('page', { page: e.pageNumber, count: doc.numPages }))
    viewer.setDocument(doc)
    linkService.setDocument(doc)
  } catch (err) {
    if (closed) return
    emit('failed', err?.name === 'PasswordException' ? 'This PDF is protected with a password.' : 'This PDF cannot be shown here.')
  }
})

onBeforeUnmount(() => {
  closed = true
  observer.disconnect()
  viewer?.setDocument(null)
  task?.destroy()
})

let factor = 1 // small wheel steps add up
function zoom(by, origin) {
  if (!ready.value) return
  factor *= by
  const now = viewer.currentScale
  const next = clampScale(now * factor)
  if (Math.abs(next - now) < 0.01) return
  factor = 1
  zoomed = true
  viewer.updateScale({ scaleFactor: next / now, drawingDelay: 300, origin })
}
function onWheel(e) {
  if (!e.ctrlKey) return
  e.preventDefault()
  // Firefox can report lines instead of pixels.
  const delta = e.deltaMode === 1 ? e.deltaY * 33 : e.deltaY
  zoom(Math.exp(-Math.max(-100, Math.min(100, delta)) * 0.0015), [e.clientX, e.clientY])
}

defineExpose({
  zoomIn: () => zoom(1.1),
  zoomOut: () => zoom(1 / 1.1),
  reset: () => {
    zoomed = false
    fit()
  },
})
</script>

<template>
  <div class="pp">
    <div ref="box" class="pp-box" :class="{ ready }" tabindex="0" @wheel="onWheel">
      <div ref="pages" class="pdfViewer"></div>
    </div>
    <span v-if="!ready" class="pp-spin"></span>
  </div>
</template>

<style scoped>
.pp { position: relative; flex: 1; min-height: 0; background: #26272b; }
/* PDF.js needs an absolutely positioned scroll box. */
.pp-box { position: absolute; inset: 0; overflow: auto; outline: none; opacity: 0; }
.pp-box.ready { opacity: 1; }
.pdfViewer { padding: 12px 0 2px; }
.pdfViewer :deep(.textLayer) { -webkit-user-select: text; user-select: text; }
.pp-spin { position: absolute; top: calc(50% - 21px); left: calc(50% - 21px); width: 42px; height: 42px; border-radius: 50%; border: 3px solid rgba(255, 255, 255, 0.2); border-top-color: #fff; animation: pp-rot 0.8s linear infinite; }
@keyframes pp-rot { to { transform: rotate(360deg); } }
</style>
