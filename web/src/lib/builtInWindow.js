// Whether the panel can show an app in its own window. An HTTPS page cannot embed an HTTP
// one (the browser blocks it), links such as smb:// are not web pages, and a phone has no
// windows: those always get a tab.
export function canEmbed(app, page, phone = false) {
  if (!app?.url || phone) return false
  let target
  try {
    target = new URL(app.url, page)
  } catch {
    return false
  }
  if (target.protocol === 'https:') return true
  return target.protocol === 'http:' && new URL(page).protocol === 'http:'
}

/** Whether only the panel's own HTTPS keeps the app out of the window. */
export const needsHttps = (app, page) => !canEmbed(app, page) && canEmbed(app, page.replace(/^https:/, 'http:'))

/** Whether a click on the app opens that window instead of a new tab. */
export const opensInWindow = (app, page, phone = false) => !!app?.builtInWindow && canEmbed(app, page, phone)
