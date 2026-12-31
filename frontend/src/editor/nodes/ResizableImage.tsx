import Image from '@tiptap/extension-image'
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react'
import { Trash2 } from 'lucide-react'
import { useRef, useState, type PointerEvent } from 'react'
import { IconButton } from '@/components/ui/Button'
import { cx } from '@/lib/utils'

const PRESETS = ['25%', '50%', '75%', '100%']
const MIN_WIDTH = 60

function parseWidth(raw: string | null | undefined): string | null {
  const value = raw?.trim()
  if (!value) return null
  if (/^\d+(\.\d+)?$/.test(value)) return `${value}px`
  return /^\d+(\.\d+)?(px|%)$/.test(value) ? value : null
}

function ImageView({ node, editor, selected, updateAttributes, deleteNode }: NodeViewProps) {
  const { src, alt, title } = node.attrs as { src: string; alt: string | null; title: string | null }
  const width = parseWidth(node.attrs.width)
  const [dragWidth, setDragWidth] = useState<number | null>(null)
  const frame = useRef<HTMLSpanElement>(null)
  const active = editor.isEditable && selected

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
      if (next !== startWidth) updateAttributes({ width: next >= max ? '100%' : `${next}px` })
    }
    handle.addEventListener('pointermove', move)
    handle.addEventListener('pointerup', end)
    handle.addEventListener('pointercancel', end)
  }

  const img = (
    <img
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
        {editor.isEditable ? (
          img
        ) : (
          <a href={src} target="_blank" rel="noopener noreferrer" title="Open full size" className="block cursor-zoom-in!">
            {img}
          </a>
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
            <span className="absolute top-2 left-2 z-10 flex w-max items-center gap-0.5 rounded-lg border bg-raised p-1 text-[13px] leading-normal shadow-pop">
              {PRESETS.map((p) => (
                <button
                  key={p}
                  type="button"
                  aria-pressed={width === p}
                  onClick={() => updateAttributes({ width: p })}
                  className={cx(
                    'h-7 rounded-md px-1.5',
                    width === p ? 'bg-accent-soft font-medium text-accent' : 'text-muted hover:bg-sunken hover:text-ink',
                  )}
                >
                  {p}
                </button>
              ))}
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
