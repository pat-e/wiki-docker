import { useEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'
import { cx, readStorage, writeStorage } from '@/lib/utils'

const KEY = 'wiki-sidebar-width'
const DEFAULT_WIDTH = 280
const MIN_WIDTH = 200
const MAX_WIDTH = 520
const KEY_STEP = 16

const maxWidth = () => Math.max(MIN_WIDTH, Math.min(MAX_WIDTH, Math.floor(window.innerWidth * 0.45)))
const clamp = (width: number, max: number) => Math.round(Math.max(MIN_WIDTH, Math.min(max, width)))

function storedWidth(): number {
  const value = readStorage<unknown>(KEY, DEFAULT_WIDTH)
  return typeof value === 'number' && Number.isFinite(value) ? value : DEFAULT_WIDTH
}

/**
 * The sidebar column. On wide screens its right edge can be dragged; the mobile drawer keeps a fixed width.
 * The width lives here so that dragging doesn't re-render the sidebar's content.
 */
export function SidebarFrame({ className, children }: { className?: string; children: ReactNode }) {
  // What the user chose. A narrow window only limits what is shown, so the choice comes back with the space.
  const [chosen, setChosen] = useState(storedWidth)
  const [max, setMax] = useState(maxWidth)
  const [dragging, setDragging] = useState(false)
  const stopDrag = useRef<(() => void) | null>(null)
  const width = clamp(chosen, max)

  useEffect(() => {
    const onResize = () => setMax(maxWidth())
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [])
  useEffect(() => () => stopDrag.current?.(), [])

  const choose = (next: number) => {
    setChosen(next)
    writeStorage(KEY, next)
  }

  const startDrag = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    e.preventDefault()
    stopDrag.current?.()
    const { pointerId, clientX: startX } = e
    let next = width
    e.currentTarget.setPointerCapture(pointerId)
    document.body.classList.add('select-none', 'cursor-col-resize')
    setDragging(true)

    const move = (ev: globalThis.PointerEvent) => {
      if (ev.pointerId !== pointerId) return
      next = clamp(width + ev.clientX - startX, maxWidth())
      setChosen(next)
    }
    const stop = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', stop)
      window.removeEventListener('pointercancel', stop)
      window.removeEventListener('blur', stop)
      document.body.classList.remove('select-none', 'cursor-col-resize')
      stopDrag.current = null
      setDragging(false)
      // A plain click must not replace the chosen width with the clamped one.
      if (next !== width) writeStorage(KEY, next)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', stop)
    window.addEventListener('pointercancel', stop)
    window.addEventListener('blur', stop)
    stopDrag.current = stop
  }

  const onKeyDown = (e: KeyboardEvent) => {
    const next = {
      ArrowLeft: width - KEY_STEP,
      ArrowRight: width + KEY_STEP,
      Home: MIN_WIDTH,
      End: max,
      Enter: DEFAULT_WIDTH,
    }[e.key]
    if (next === undefined) return
    e.preventDefault()
    choose(clamp(next, max))
  }

  return (
    <aside
      className={cx('w-72 lg:relative lg:w-(--sidebar-width)', className)}
      style={{ '--sidebar-width': `${width}px` } as CSSProperties}
    >
      {children}
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize sidebar"
        aria-valuemin={MIN_WIDTH}
        aria-valuemax={max}
        aria-valuenow={width}
        tabIndex={0}
        title="Drag to resize, double-click to reset"
        onPointerDown={startDrag}
        onDoubleClick={() => choose(DEFAULT_WIDTH)}
        onKeyDown={onKeyDown}
        className="group absolute inset-y-0 -right-1.5 w-2 cursor-col-resize touch-none outline-none! max-lg:hidden"
      >
        <span
          className={cx(
            'absolute inset-y-0 left-0 w-0.5 transition-colors group-hover:bg-accent group-focus-visible:bg-accent',
            dragging && 'bg-accent',
          )}
        />
      </div>
    </aside>
  )
}
