import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { cx } from '@/lib/utils'

interface PopoverProps {
  anchor: RefObject<HTMLElement | null>
  onClose: () => void
  /** Where focus goes after Escape, instead of back to the anchor. */
  onEscape?: () => void
  children: ReactNode
  align?: 'start' | 'end'
  className?: string
  role?: string
  label?: string
}

/** Floating panel anchored to an element, clamped to the viewport and rendered outside scroll containers. */
export function Popover({ anchor, onClose, onEscape, children, align = 'start', className, role, label }: PopoverProps) {
  const ref = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null)
  const close = useRef(onClose)
  close.current = onClose
  const escape = useRef(onEscape)
  escape.current = onEscape

  useLayoutEffect(() => {
    const place = () => {
      const a = anchor.current?.getBoundingClientRect()
      const p = ref.current
      if (!a || !p) return
      const { offsetWidth: w, offsetHeight: h } = p
      const left = Math.max(8, Math.min(align === 'end' ? a.right - w : a.left, window.innerWidth - w - 8))
      const below = a.bottom + 4
      const top = below + h > window.innerHeight - 8 && a.top - h - 4 > 8 ? a.top - h - 4 : below
      setPos({ top, left })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [anchor, align])

  useEffect(() => {
    const onDown = (e: PointerEvent) => {
      const t = e.target as Node
      if (!ref.current?.contains(t) && !anchor.current?.contains(t)) close.current()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      close.current()
      if (escape.current) escape.current()
      else anchor.current?.focus()
    }
    document.addEventListener('pointerdown', onDown, true)
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onDown, true)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [anchor])

  return createPortal(
    <div
      ref={ref}
      role={role}
      aria-label={label}
      style={{ top: pos?.top ?? 0, left: pos?.left ?? 0, opacity: pos ? undefined : 0 }}
      className={cx('fixed z-50 max-w-[calc(100vw-1rem)] rounded-lg border bg-raised shadow-pop', className)}
    >
      {children}
    </div>,
    document.body,
  )
}

interface MenuProps {
  trigger: (props: {
    ref: RefObject<HTMLButtonElement | null>
    onClick: () => void
    'aria-expanded': boolean
    'aria-haspopup': 'menu'
  }) => ReactNode
  children: (close: () => void) => ReactNode
  align?: 'start' | 'end'
  className?: string
  label: string
}

export function Menu({ trigger, children, align = 'end', className, label }: MenuProps) {
  const [open, setOpen] = useState(false)
  const anchor = useRef<HTMLButtonElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const close = () => setOpen(false)

  useEffect(() => {
    if (open) list.current?.querySelector<HTMLElement>('[role^="menuitem"]')?.focus({ preventScroll: true })
  }, [open])

  return (
    <>
      {trigger({ ref: anchor, onClick: () => setOpen((o) => !o), 'aria-expanded': open, 'aria-haspopup': 'menu' })}
      {open && (
        <Popover
          anchor={anchor}
          onClose={close}
          align={align}
          role="menu"
          label={label}
          className={cx('max-h-[70vh] min-w-52 overflow-y-auto p-1', className)}
        >
          <div
            ref={list}
            onKeyDown={(e) => {
              if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
              e.preventDefault()
              const items = [...e.currentTarget.querySelectorAll<HTMLElement>('[role^="menuitem"]')]
              const i = items.indexOf(document.activeElement as HTMLElement)
              items[(i + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus()
            }}
          >
            {children(close)}
          </div>
        </Popover>
      )}
    </>
  )
}

const itemClass =
  'flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left hover:bg-sunken focus-visible:bg-sunken focus-visible:outline-none'

export function MenuItem({
  icon,
  children,
  onSelect,
  danger,
  checked,
}: {
  icon?: ReactNode
  children: ReactNode
  onSelect: () => void
  danger?: boolean
  checked?: boolean
}) {
  return (
    <button
      type="button"
      role={checked === undefined ? 'menuitem' : 'menuitemradio'}
      aria-checked={checked}
      onClick={onSelect}
      className={cx(itemClass, danger && 'text-danger', checked && 'font-medium text-accent')}
    >
      {icon && <span className={cx('shrink-0', !danger && !checked && 'text-faint')}>{icon}</span>}
      <span className="min-w-0 flex-1">{children}</span>
    </button>
  )
}

export function MenuLink({ icon, children, href, onSelect }: { icon?: ReactNode; children: ReactNode; href: string; onSelect: () => void }) {
  return (
    <a role="menuitem" href={href} download onClick={onSelect} className={itemClass}>
      {icon && <span className="shrink-0 text-faint">{icon}</span>}
      <span className="min-w-0 flex-1">{children}</span>
    </a>
  )
}

export const MenuSeparator = () => <div role="separator" className="my-1 border-t" />
