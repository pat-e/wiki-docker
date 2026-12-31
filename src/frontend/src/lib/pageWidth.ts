import { useSyncExternalStore } from 'react'
import { cx } from './utils'

export type PageWidth = 'full' | 'compact'

const KEY = 'wiki-page-width'
const listeners = new Set<() => void>()

function read(): PageWidth {
  try {
    return localStorage.getItem(KEY) === 'compact' ? 'compact' : 'full'
  } catch {
    return 'full'
  }
}

let pref = read()

export function setPageWidth(next: PageWidth) {
  pref = next
  try {
    localStorage.setItem(KEY, next)
  } catch {
    // The width still applies for this session.
  }
  listeners.forEach((l) => l())
}

export function usePageWidth(): PageWidth {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
    () => pref,
  )
}

/** Classes for the content column of a page. `compactMax` limits the centred layout. */
export function usePageColumn(compactMax = 'max-w-[52rem]'): string {
  return usePageWidth() === 'compact'
    ? cx('mx-auto px-5 pt-8 pb-20 sm:px-8', compactMax)
    : 'px-6 pt-6 pb-20 sm:px-10 sm:pt-8'
}
