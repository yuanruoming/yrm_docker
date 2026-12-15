// Reads what was dropped or chosen as { dirs: ['a', 'a/b'], files: [{ dir: 'a/b', file }] }.

function readAll(reader) {
  return new Promise((resolve, reject) => {
    const out = []
    const next = () => reader.readEntries((batch) => { // at most 100 at a time
      if (!batch.length) return resolve(out)
      out.push(...batch)
      next()
    }, reject)
    next()
  })
}

async function walk(entry, dir, out) {
  if (entry.isFile) {
    out.files.push({ dir, file: await new Promise((r, x) => entry.file(r, x)) })
    return
  }
  const path = dir ? `${dir}/${entry.name}` : entry.name
  out.dirs.push(path)
  for (const child of await readAll(entry.createReader())) await walk(child, path, out)
}

export async function fromDrop(dataTransfer) {
  // The list is emptied as soon as the drop event is over: take the entries out first.
  const entries = [...dataTransfer.items].map((i) => i.webkitGetAsEntry?.()).filter(Boolean)
  const out = { dirs: [], files: [] }
  for (const e of entries) await walk(e, '', out)
  return out
}

// <input webkitdirectory>
export function fromFolderInput(files) {
  const dirs = new Set()
  const out = files.map((file) => {
    const parts = file.webkitRelativePath.split('/').slice(0, -1)
    parts.forEach((_, i) => dirs.add(parts.slice(0, i + 1).join('/')))
    return { dir: parts.join('/'), file }
  })
  return { dirs: [...dirs], files: out }
}
