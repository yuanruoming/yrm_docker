// PDF.js draws the pages; loaded only when a PDF is opened.

let loading = null

export function loadPdfjs() {
  loading ??= (async () => {
    const [lib, worker] = await Promise.all([
      import('pdfjs-dist'),
      import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
      import('pdfjs-dist/web/pdf_viewer.css'),
    ])
    lib.GlobalWorkerOptions.workerSrc = worker.default
    // This module takes PDF.js from a global that the one above sets.
    const view = await import('pdfjs-dist/web/pdf_viewer.mjs')
    return { lib, view }
  })()
  loading.catch(() => { loading = null })
  return loading
}

export const MIN_SCALE = 0.25
export const MAX_SCALE = 5

// Scale that a PDF opens with (1 = real size): real size in the normal window, a bit
// larger in a wide one, never wider than the window. Widths in pixels.
export function autoScale(areaWidth, pageWidth) {
  if (!areaWidth || !pageWidth) return 1
  const fit = (areaWidth - 40) / pageWidth
  const comfortable = Math.min(1.25, Math.max(1, (areaWidth * 0.6) / pageWidth))
  return Math.max(MIN_SCALE, Math.min(fit, comfortable))
}

export const clampScale = (s) => Math.min(MAX_SCALE, Math.max(MIN_SCALE, s))
