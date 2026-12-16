// Geometry of the photo viewer. x / y: distance of the picture's center from the middle.

// Size on screen at scale 1: fits the area, small pictures are not enlarged.
export function fitSize({ width, height }, area) {
  if (!width || !height || !area.w || !area.h) return { w: 0, h: 0 }
  const k = Math.min(1, area.w / width, area.h / height)
  return { w: width * k, h: height * k }
}

// Zooms so that the point `at` stays where it is.
export function zoomAt(view, scale, at) {
  const k = scale / view.scale
  return { scale, x: at.x - (at.x - view.x) * k, y: at.y - (at.y - view.y) * k }
}

// Keeps the picture from being moved out of sight.
export function clampPan({ scale, x, y }, box, area) {
  const mx = Math.max(0, (box.w * scale - area.w) / 2)
  const my = Math.max(0, (box.h * scale - area.h) / 2)
  return { x: Math.min(mx, Math.max(-mx, x)), y: Math.min(my, Math.max(-my, y)) }
}
