// Whether an app opens in a window of the panel instead of a new tab.
// An HTTPS page cannot embed an HTTP one (the browser blocks it), and links such as
// smb:// are not web pages: those always get a tab, whatever the app is set to.
export function opensInWindow(app, page, phone = false) {
  if (!app?.builtInWindow || phone) return false
  let target
  try {
    target = new URL(app.url, page)
  } catch {
    return false
  }
  if (target.protocol === 'https:') return true
  return target.protocol === 'http:' && new URL(page).protocol === 'http:'
}
