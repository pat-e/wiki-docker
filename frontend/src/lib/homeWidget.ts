import { useSyncExternalStore } from 'react'

export type HomeWidget = 'blank' | 'heatmap' | 'scratchpad' | 'image'

export const HOME_WIDGETS: { value: HomeWidget; label: string }[] = [
  { value: 'blank', label: 'Blank' },
  { value: 'heatmap', label: 'Edit activity' },
  { value: 'scratchpad', label: 'Quick scratchpad' },
  { value: 'image', label: 'Pinned image' },
]

const KEY = 'wiki-home-widget'

function read(): HomeWidget {
  try {
    const saved = localStorage.getItem(KEY)
    return HOME_WIDGETS.find((w) => w.value === saved)?.value ?? 'heatmap'
  } catch {
    return 'heatmap'
  }
}

let pref = read()
const listeners = new Set<() => void>()

function apply(next: HomeWidget) {
  pref = next
  listeners.forEach((notify) => notify())
}

window.addEventListener('storage', (event) => {
  if (event.key === KEY || event.key === null) apply(read())
})

export function setHomeWidget(next: HomeWidget) {
  try {
    localStorage.setItem(KEY, next)
  } catch {
    // The choice still applies for this session.
  }
  apply(next)
}

export function useHomeWidget() {
  return useSyncExternalStore(
    (notify) => {
      listeners.add(notify)
      return () => listeners.delete(notify)
    },
    () => pref,
  )
}
