import { ChevronLeft, ChevronRight, Download, ExternalLink, Image as ImageIcon, Maximize2, Minus, Plus, X } from 'lucide-react'
import { useEffect, useId, useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { cx } from '@/lib/utils'

export interface LightboxImage {
  src: string
  title: string
  caption?: string
  /** Suggested name for the download. */
  filename?: string
}

interface Props {
  items: LightboxImage[]
  initialIndex?: number
  onClose: () => void
}

/** Room kept free around the image at its default size, for the bars laid over the stage. */
const MARGIN_X = 64
const MARGIN_Y = 120
/** Taller when a caption pill sits above the zoom bar. */
const MARGIN_Y_CAPTION = 208
const MAX_SCALE = 4
const STEPS = [0.25, 0.33, 0.5, 0.67, 0.75, 1, 1.25, 1.5, 2, 2.5, 3, MAX_SCALE]
const CHROME = 'grid size-9 shrink-0 place-items-center rounded-md text-white/85 hover:bg-white/15 hover:text-white focus-visible:outline-white! disabled:cursor-default disabled:opacity-35 disabled:hover:bg-transparent'

interface View {
  /** null follows the default size, also when the window changes. */
  zoom: number | null
  x: number
  y: number
}
const RESET: View = { zoom: null, x: 0, y: 0 }

const clamp = (v: number, limit: number) => Math.max(-limit, Math.min(limit, v))

function downloadHref(src: string): string {
  const url = new URL(src, location.href)
  if (url.origin !== location.origin || !url.pathname.startsWith('/api/attachments/')) return src
  url.searchParams.set('download', '1')
  return url.pathname + url.search
}

/** Full-window image viewer. A native <dialog>, so it stacks above other dialogs and traps focus. */
export function ImageLightbox({ items, initialIndex = 0, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const press = useRef<{ x: number; y: number; ox: number; oy: number; onImage: boolean; moved: boolean; down: boolean } | null>(null)
  const titleId = useId()
  const [index, setIndex] = useState(initialIndex)
  const [size, setSize] = useState({ w: 0, h: 0 })
  const [loaded, setLoaded] = useState<{ src: string; w: number; h: number } | null>(null)
  const [failed, setFailed] = useState<string | null>(null)
  const [view, setView] = useState<View>(RESET)
  const [grabbing, setGrabbing] = useState(false)

  const item = items[index]!
  const caption = item.caption && item.caption !== item.title ? item.caption : null
  const natural = loaded?.src === item.src ? loaded : null
  const ready = !!natural && size.w > 0
  const room = { w: Math.max(1, size.w - MARGIN_X), h: Math.max(1, size.h - (caption ? MARGIN_Y_CAPTION : MARGIN_Y)) }
  const fill = ready ? Math.min(MAX_SCALE, room.w / natural.w, room.h / natural.h) : 1
  const fit = Math.min(1, fill)
  const min = Math.min(0.25, fit)
  const scale = view.zoom ?? fit
  const width = natural ? natural.w * scale : 0
  const height = natural ? natural.h * scale : 0
  const limit = { x: Math.max(0, (width - room.w) / 2), y: Math.max(0, (height - room.h) / 2) }
  const pannable = ready && (limit.x > 0.5 || limit.y > 0.5)
  const x = clamp(view.x, limit.x)
  const y = clamp(view.y, limit.y)

  /** Zooms while keeping the point at (cx, cy), measured from the stage centre, where it is. */
  const zoomTo = (next: number | null, cx = 0, cy = 0) => {
    if (next === null) return setView(RESET)
    const to = Math.max(min, Math.min(MAX_SCALE, next))
    if (!natural) return
    const k = to / scale
    setView({
      zoom: to,
      x: clamp(cx - (cx - x) * k, Math.max(0, (natural.w * to - room.w) / 2)),
      y: clamp(cy - (cy - y) * k, Math.max(0, (natural.h * to - room.h) / 2)),
    })
  }
  const zoomIn = () => zoomTo(STEPS.find((s) => s > scale + 0.001) ?? MAX_SCALE)
  const zoomOut = () => zoomTo([...STEPS].reverse().find((s) => s < scale - 0.001 && s > min) ?? min)
  const go = (to: number) => {
    if (to < 0 || to >= items.length) return
    setIndex(to)
    setView(RESET)
  }

  // Small images already show at 100%, so for them "fit" means filling the window.
  const atActual = Math.abs(scale - 1) < 0.001
  const fitted = ready && !atActual && Math.abs(scale - fill) < 0.001
  const fitToScreen = () => zoomTo(fit < 1 ? null : fill)
  const clickImage = () => zoomTo(scale < 0.999 ? 1 : scale < 1.001 ? 2 : null)

  const handlers = useRef({ zoomIn, zoomOut, zoomTo, go, scale })
  handlers.current = { zoomIn, zoomOut, zoomTo, go, scale }

  useEffect(() => {
    const el = dialog.current!
    const opener = document.activeElement
    if (!el.open) el.showModal()
    el.focus()
    return () => {
      el.close()
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true })
    }
  }, [])

  useLayoutEffect(() => {
    const el = stage.current!
    const measure = () => setSize({ w: el.clientWidth, h: el.clientHeight })
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    const el = dialog.current!
    // Captured on the window: a button that becomes disabled drops focus to <body>, and page shortcuts
    // (such as "e" to edit) must not act behind the viewer.
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as Node
      if (e.ctrlKey || e.metaKey || e.altKey || (target !== document.body && !el.contains(target))) return
      e.stopPropagation()
      const h = handlers.current
      if (e.key === '+' || e.key === '=') h.zoomIn()
      else if (e.key === '-') h.zoomOut()
      else if (e.key === '0') h.zoomTo(null)
      else if (e.key === '1') h.zoomTo(1)
      else if (e.key === 'ArrowLeft') h.go(index - 1)
      else if (e.key === 'ArrowRight') h.go(index + 1)
      else return
      e.preventDefault()
    }
    // React's wheel listener is passive and can't stop the page from scrolling.
    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      const box = stage.current!.getBoundingClientRect()
      const delta = Math.max(-100, Math.min(100, e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY))
      handlers.current.zoomTo(
        handlers.current.scale * Math.exp(-delta * 0.002),
        e.clientX - box.left - box.width / 2,
        e.clientY - box.top - box.height / 2,
      )
    }
    window.addEventListener('keydown', onKey, true)
    el.addEventListener('wheel', onWheel, { passive: false })
    return () => {
      window.removeEventListener('keydown', onKey, true)
      el.removeEventListener('wheel', onWheel)
    }
  }, [index])

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    press.current = { x: e.clientX, y: e.clientY, ox: x, oy: y, onImage: (e.target as Element).tagName === 'IMG', moved: false, down: true }
    e.currentTarget.setPointerCapture(e.pointerId)
  }
  const onPointerMove = (e: PointerEvent) => {
    const p = press.current
    if (!p?.down) return
    const dx = e.clientX - p.x
    const dy = e.clientY - p.y
    if (!p.moved && Math.hypot(dx, dy) < 5) return
    p.moved = true
    if (!pannable) return
    setGrabbing(true)
    setView({ zoom: scale, x: clamp(p.ox + dx, limit.x), y: clamp(p.oy + dy, limit.y) })
  }
  const release = () => {
    if (press.current) press.current.down = false
    setGrabbing(false)
  }
  // Acting on click, not pointerup, so a tap that closes the viewer can't fall through to the page.
  const onClick = () => {
    const p = press.current
    press.current = null
    if (!p || p.moved) return
    if (p.onImage) clickImage()
    else onClose()
  }

  const chevron = (to: number, label: string, side: string, icon: ReactNode) =>
    to >= 0 &&
    to < items.length && (
      <button
        type="button"
        aria-label={label}
        title={label}
        onClick={() => go(to)}
        className={cx(CHROME, 'absolute top-1/2 size-11! -translate-y-1/2 rounded-full! bg-black/50', side)}
      >
        {icon}
      </button>
    )

  return (
    <dialog
      ref={dialog}
      tabIndex={-1}
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault()
        e.stopPropagation()
        onClose()
      }}
      className="fixed inset-0 m-0 h-dvh max-h-none w-full max-w-none overflow-hidden border-0 bg-black/85 p-0 text-white! outline-none! backdrop:bg-transparent"
    >
      <div
        ref={stage}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={release}
        onPointerCancel={release}
        onClick={onClick}
        className="absolute inset-0 flex touch-pinch-zoom items-center justify-center overflow-hidden select-none"
      >
        <img
          key={item.src}
          src={item.src}
          alt={item.caption || item.title}
          draggable={false}
          onLoad={(e) => {
            const { naturalWidth: w, naturalHeight: h } = e.currentTarget
            // SVGs without a size of their own report 0.
            setLoaded({ src: item.src, w: w || 800, h: h || 600 })
          }}
          onError={() => setFailed(item.src)}
          className={cx(
            'max-w-none shrink-0',
            !ready && 'invisible',
            pannable ? (grabbing ? 'cursor-grabbing' : 'cursor-grab') : scale > 1.001 ? 'cursor-zoom-out' : 'cursor-zoom-in',
          )}
          style={ready ? { width, height, transform: `translate(${x}px, ${y}px)` } : undefined}
        />
        {!natural && (
          <span role="status" className="absolute text-white/70">
            {failed === item.src ? 'This image couldn’t be loaded.' : 'Loading…'}
          </span>
        )}
      </div>

      <div className="absolute inset-x-0 top-0 flex h-13 items-center gap-2 bg-black/50 pr-2 pl-4">
        <ImageIcon size={16} className="shrink-0 text-white/70" />
        <h2 id={titleId} className="min-w-0 truncate text-sm font-medium">
          {item.title}
        </h2>
        {items.length > 1 && (
          <span aria-live="polite" className="shrink-0 rounded bg-white/15 px-1.5 py-0.5 text-xs tabular-nums">
            {index + 1} / {items.length}
          </span>
        )}
        <span className="flex-1" />
        <a href={downloadHref(item.src)} download={item.filename ?? ''} aria-label="Download" title="Download" className={CHROME}>
          <Download size={17} />
        </a>
        <a href={item.src} target="_blank" rel="noopener noreferrer" aria-label="Open in new tab" title="Open in new tab" className={CHROME}>
          <ExternalLink size={17} />
        </a>
        <button type="button" aria-label="Close" title="Close (Esc)" onClick={onClose} className={CHROME}>
          <X size={19} />
        </button>
      </div>

      {chevron(index - 1, 'Previous image', 'left-2', <ChevronLeft size={24} />)}
      {chevron(index + 1, 'Next image', 'right-2', <ChevronRight size={24} />)}

      <div className="pointer-events-none absolute inset-x-0 bottom-4 flex flex-col items-center gap-2 px-3">
        {caption && (
          <p className="pointer-events-auto max-w-xl truncate rounded-md bg-black/60 px-2.5 py-1 text-[13px]">{caption}</p>
        )}
        <div className="pointer-events-auto flex items-center gap-0.5 rounded-full border border-white/15 bg-neutral-900/90 px-1.5 py-1 shadow-lg">
          <button type="button" aria-label="Zoom out" title="Zoom out (-)" disabled={!ready || scale <= min + 0.001} onClick={zoomOut} className={CHROME}>
            <Minus size={17} />
          </button>
          <span className="w-13 text-center text-[13px] tabular-nums">{ready ? `${Math.round(scale * 100)}%` : '–'}</span>
          <button type="button" aria-label="Zoom in" title="Zoom in (+)" disabled={!ready || scale >= MAX_SCALE - 0.001} onClick={zoomIn} className={CHROME}>
            <Plus size={17} />
          </button>
          <span className="mx-1 h-5 w-px bg-white/20" />
          <button
            type="button"
            aria-label="Actual size (100%)"
            title="Actual size (100%)"
            aria-pressed={ready && atActual}
            disabled={!ready}
            onClick={() => zoomTo(1)}
            className={cx(CHROME, 'w-auto! px-2 text-[13px] tabular-nums', ready && atActual && 'bg-white/20 text-white')}
          >
            100%
          </button>
          <button
            type="button"
            aria-label="Fit to screen"
            title="Fit to screen"
            aria-pressed={fitted}
            disabled={!ready}
            onClick={fitToScreen}
            className={cx(CHROME, 'flex! w-auto! items-center gap-1.5 px-2 text-[13px]', fitted && 'bg-white/20 text-white')}
          >
            <Maximize2 size={15} />
            Fit
          </button>
        </div>
      </div>
    </dialog>
  )
}
