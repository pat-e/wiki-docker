import Image from '@tiptap/extension-image'
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react'
import { Trash2 } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from 'react'
import { IconButton } from '@/components/ui/Button'
import { cx } from '@/lib/utils'
import { useOpenImage } from '../ImageLightboxContext'

/** Shares of the image's own size. 100% is stored as no width at all. */
const PRESETS = [25, 50, 75, 100, 150]
const MIN_WIDTH = 60
/** Dragging this close to the original size snaps to it. */
const SNAP = 6

function parseWidth(raw: string | null | undefined): string | null {
  const value = raw?.trim()
  // "100%" was once saved for the 100% preset and stretched images to the editor width.
  if (!value || value === '100%') return null
  if (/^\d+(\.\d+)?$/.test(value)) return `${value}px`
  return /^\d+(\.\d+)?(px|%)$/.test(value) ? value : null
}

function ImageView({ node, editor, selected, getPos, updateAttributes, deleteNode }: NodeViewProps) {
  const { src, alt, title } = node.attrs as { src: string; alt: string | null; title: string | null }
  const width = parseWidth(node.attrs.width)
  const [dragWidth, setDragWidth] = useState<number | null>(null)
  const frame = useRef<HTMLSpanElement>(null)
  const imgRef = useRef<HTMLImageElement>(null)
  const active = editor.isEditable && selected
  const openImage = useOpenImage()
  const [loaded, setLoaded] = useState<{ src: string; width: number } | null>(null)
  const naturalWidth = loaded?.src === src ? loaded.width : 0
  const [containerWidth, setContainerWidth] = useState(0)

  const measure = () => {
    const el = imgRef.current
    if (el?.complete && el.naturalWidth > 0) setLoaded({ src, width: el.naturalWidth })
  }
  // A cached image can be complete before React listens for its load event.
  useEffect(measure, [src])

  useLayoutEffect(() => {
    const parent = frame.current?.parentElement
    if (!active || !parent) return
    setContainerWidth(parent.clientWidth)
    const observer = new ResizeObserver(() => setContainerWidth(parent.clientWidth))
    observer.observe(parent)
    return () => observer.disconnect()
  }, [active])

  /** Pixel width of a preset. Images wider than the editor scale from the editor width, so each step shows. */
  const presetWidth = (percent: number) => {
    const container = containerWidth || frame.current?.parentElement?.clientWidth || naturalWidth
    // Enlarging goes from the image's own size, up to the editor width.
    if (percent > 100) return Math.min(container, Math.round((naturalWidth * percent) / 100))
    const base = naturalWidth > 0 ? Math.min(naturalWidth, container) : container
    return Math.max(MIN_WIDTH, Math.round((base * percent) / 100))
  }
  const pixels = width?.endsWith('px') ? parseFloat(width) : null
  const near = (target: number) => pixels !== null && Math.abs(pixels - target) <= 2

  const startResize = (e: PointerEvent<HTMLSpanElement>) => {
    e.preventDefault()
    const handle = e.currentTarget
    const box = frame.current
    if (!box?.parentElement) return
    const startX = e.clientX
    const startWidth = box.offsetWidth
    const max = box.parentElement.clientWidth
    let next = startWidth
    handle.setPointerCapture(e.pointerId)
    const move = (ev: globalThis.PointerEvent) => {
      next = Math.round(Math.max(MIN_WIDTH, Math.min(max, startWidth + ev.clientX - startX)))
      setDragWidth(next)
    }
    const end = () => {
      handle.removeEventListener('pointermove', move)
      handle.removeEventListener('pointerup', end)
      handle.removeEventListener('pointercancel', end)
      setDragWidth(null)
      if (next === startWidth) return
      const original = naturalWidth > 0 && naturalWidth <= max && Math.abs(next - naturalWidth) <= SNAP
      updateAttributes({ width: original ? null : `${next}px` })
    }
    handle.addEventListener('pointermove', move)
    handle.addEventListener('pointerup', end)
    handle.addEventListener('pointercancel', end)
  }

  const img = (
    <img
      ref={imgRef}
      onLoad={measure}
      src={src}
      alt={alt ?? ''}
      title={title ?? undefined}
      draggable={false}
      className={cx('block h-auto max-w-full rounded-md', (width !== null || dragWidth !== null) && 'w-full')}
    />
  )

  return (
    <NodeViewWrapper className="image-block" data-drag-handle={editor.isEditable || undefined}>
      <span
        ref={frame}
        contentEditable={false}
        className="relative inline-block max-w-full align-top"
        style={{ width: dragWidth ? `${dragWidth}px` : (width ?? undefined) }}
      >
        {editor.isEditable || !openImage ? (
          img
        ) : (
          <button
            type="button"
            aria-label={alt ? `View image: ${alt}` : 'View image'}
            onClick={() => {
              const pos = getPos()
              if (pos !== undefined) openImage(pos)
            }}
            className="block max-w-full cursor-zoom-in!"
          >
            {img}
          </button>
        )}
        {active && (
          <>
            <span
              role="separator"
              aria-label="Drag to resize"
              onPointerDown={startResize}
              onMouseDown={(e) => e.preventDefault()}
              className="absolute top-1/2 -right-2 flex h-16 w-4 -translate-y-1/2 cursor-ew-resize touch-none items-center justify-center"
            >
              <span className="h-12 w-1.5 rounded-full border border-white bg-accent-solid shadow" />
            </span>
            <span className="absolute top-2 left-2 z-10 flex w-max max-w-[calc(100vw-3rem)] flex-wrap items-center gap-0.5 rounded-lg border bg-raised p-1 text-[13px] leading-normal shadow-pop">
              {PRESETS.map((p) => {
                const original = p === 100
                const enlarge = p > 100
                const fullWidth = containerWidth > 0 && naturalWidth >= containerWidth - 2
                const disabled = enlarge && (naturalWidth === 0 || fullWidth)
                const size = original ? naturalWidth : naturalWidth && presetWidth(p)
                const pressed = original
                  ? width === null || (naturalWidth > 0 && near(naturalWidth))
                  : enlarge
                    ? !disabled && width !== null && !near(naturalWidth) && near(size)
                    : width === `${p}%` || near(presetWidth(p))
                return (
                  <button
                    key={p}
                    type="button"
                    aria-pressed={pressed}
                    title={
                      enlarge && naturalWidth > 0 && fullWidth
                        ? 'Already at full page width'
                        : `${original ? 'Original size' : `${p}%`}${size ? ` (${size} px)` : ''}`
                    }
                    disabled={disabled}
                    onClick={() => updateAttributes({ width: original ? null : `${presetWidth(p)}px` })}
                    className={cx(
                      'h-7 rounded-md px-1.5 disabled:cursor-default disabled:opacity-35 disabled:hover:bg-transparent',
                      pressed ? 'bg-accent-soft font-medium text-accent' : 'text-muted hover:bg-sunken hover:text-ink',
                    )}
                  >
                    {p}%
                  </button>
                )
              })}
              <input
                aria-label="Image description (alt text)"
                placeholder="Describe image"
                defaultValue={alt ?? ''}
                onBlur={(e) => e.target.value !== (alt ?? '') && updateAttributes({ alt: e.target.value })}
                onKeyDown={(e) => {
                  if (e.key !== 'Enter' && e.key !== 'Escape') return
                  e.preventDefault()
                  e.stopPropagation()
                  if (e.key === 'Escape') e.currentTarget.value = alt ?? ''
                  e.currentTarget.blur()
                  editor.commands.focus()
                }}
                className="field mx-1 h-7 w-36 py-0! text-[13px]"
              />
              <IconButton label="Remove image" size="sm" onClick={deleteNode}>
                <Trash2 size={14} />
              </IconButton>
            </span>
          </>
        )}
      </span>
    </NodeViewWrapper>
  )
}

export const ResizableImage = Image.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      width: {
        default: null,
        parseHTML: (el) => parseWidth(el.style.width) ?? parseWidth(el.getAttribute('width')),
        renderHTML: (attrs) => {
          const width = parseWidth(attrs.width)
          return width ? { style: `width: ${width}` } : {}
        },
      },
    }
  },
  addNodeView() {
    return ReactNodeViewRenderer(ImageView)
  },
})
