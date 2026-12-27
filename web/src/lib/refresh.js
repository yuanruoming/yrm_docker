/** Runs load one at a time. A call during a run gets the run after it: the current one may
 *  have read its data before whatever the caller is waiting for. That run is silent. */
export function oneAtATime(load) {
  let running = null
  let next = null
  const start = (silent) => {
    running = load(silent).finally(() => { running = null })
    return running
  }
  return (silent = false) => {
    if (next) return next
    if (!running) return start(silent)
    const again = () => {
      next = null
      return start(true)
    }
    next = running.then(again, again)
    return next
  }
}
