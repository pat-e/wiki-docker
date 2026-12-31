import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import { createPortal } from 'react-dom'
import { cx } from '@/lib/utils'
import type { SlashStore } from './slash'

const WIDTH = 296

export function SlashMenu({ store }: { store: SlashStore }) {
  const state = useSyncExternalStore(store.subscribe, store.get)
  const ref = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState({ top: 0, left: 0 })
  const items = state?.items
  const rect = state?.rect

  useLayoutEffect(() => {
    if (!rect) return
    const place = () => {
      const r = rect()
      const height = ref.current?.offsetHeight ?? 0
      if (!r) return
      const fitsBelow = r.bottom + 6 + height < window.innerHeight - 8
      setPos({
        top: fitsBelow ? r.bottom + 6 : Math.max(8, r.top - height - 6),
        left: Math.max(8, Math.min(r.left, window.innerWidth - WIDTH - 8)),
      })
    }
    place()
    window.addEventListener('scroll', place, true)
    window.addEventListener('resize', place)
    return () => {
      window.removeEventListener('scroll', place, true)
      window.removeEventListener('resize', place)
    }
  }, [rect, items])

  const selected = state?.selected
  useEffect(() => {
    ref.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [selected, items])

  if (!state) return null
  return createPortal(
    <div
      ref={ref}
      role="listbox"
      aria-label="Insert block"
      style={{ ...pos, width: WIDTH }}
      className="fixed z-50 max-h-80 overflow-y-auto rounded-lg border bg-raised p-1 shadow-pop"
    >
      {state.items.map((item, i) => (
        <button
          key={item.id}
          type="button"
          role="option"
          tabIndex={-1}
          aria-selected={i === state.selected}
          onMouseMove={() => store.select(i)}
          // Keep the text cursor in the document while clicking.
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => state.choose(item)}
          className={cx(
            'flex w-full items-center gap-3 rounded-md px-2 py-1.5 text-left',
            i === state.selected && 'bg-accent-soft',
          )}
        >
          <item.icon size={17} className={cx('shrink-0', i === state.selected ? 'text-accent' : 'text-muted')} />
          <span className="min-w-0">
            <span className="block truncate font-medium">{item.title}</span>
            <span className="block truncate text-xs text-muted">{item.hint}</span>
          </span>
        </button>
      ))}
    </div>,
    document.body,
  )
}
