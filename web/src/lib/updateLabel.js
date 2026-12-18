// Builds between two releases carry the same version, so they get no name.
export function updateLabel(next, current) {
  if (!next) return 'Not checked'
  if (!next.available) return 'Up to date'
  return next.version && next.version !== current ? `${next.version} available` : 'New build available'
}
