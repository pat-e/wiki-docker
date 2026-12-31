import { useSyncExternalStore } from 'react'

/** How much of the sidebar tree opens below the page that is navigated to. */
export type TreeExpand = 'one' | 'all'

const KEY = 'wiki-tree-expand'
const listeners = new Set<() => void>()

function read(): TreeExpand {
  try {
    return localStorage.getItem(KEY) === 'all' ? 'all' : 'one'
  } catch {
    return 'one'
  }
}

let pref = read()

export function setTreeExpand(next: TreeExpand) {
  pref = next
  try {
    localStorage.setItem(KEY, next)
  } catch {
    // The choice still applies for this session.
  }
  listeners.forEach((l) => l())
}

export function useTreeExpand(): TreeExpand {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
    () => pref,
  )
}
