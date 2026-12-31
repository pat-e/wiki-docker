// Shared by the page editor and by actions outside it (sign out) that would discard edits.
let dirty = false

export const unsaved = {
  get: () => dirty,
  set: (value: boolean) => {
    dirty = value
  },
}

window.addEventListener('beforeunload', (e) => {
  if (dirty) e.preventDefault()
})
