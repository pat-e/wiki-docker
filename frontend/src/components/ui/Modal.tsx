import { X } from 'lucide-react'
import { useEffect, useId, useRef, type ReactNode } from 'react'
import { cx } from '@/lib/utils'
import { IconButton } from './Button'

interface ModalProps {
  title: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  /** Tailwind max-width class. */
  width?: string
  /** Drops the title bar and body padding; the title stays available to assistive tech. */
  bare?: boolean
  className?: string
}

/** Native <dialog>: focus trapping, Escape and stacking of nested dialogs come from the browser. */
export function Modal({ title, onClose, children, footer, width = 'max-w-lg', bare, className }: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const pressedBackdrop = useRef(false)

  useEffect(() => {
    const dialog = ref.current
    const opener = document.activeElement
    if (dialog && !dialog.open) dialog.showModal()
    return () => {
      dialog?.close()
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true })
    }
  }, [])

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(e) => {
        // React also bubbles cancel from dialogs nested in the tree; only handle our own.
        if (e.target !== e.currentTarget) return
        e.preventDefault()
        onClose()
      }}
      onMouseDown={(e) => {
        pressedBackdrop.current = e.target === e.currentTarget
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget && pressedBackdrop.current) onClose()
      }}
      className={cx(
        'fixed inset-0 m-auto mt-[min(10vh,6rem)] max-h-[min(84vh,56rem)] w-[calc(100vw-1.5rem)] flex-col overflow-hidden rounded-xl border bg-raised p-0 shadow-pop open:flex',
        width,
        className,
      )}
    >
      {bare ? (
        <h2 id={titleId} className="sr-only">
          {title}
        </h2>
      ) : (
        <div className="flex shrink-0 items-center justify-between gap-4 border-b py-3 pr-3 pl-5">
          <h2 id={titleId} className="truncate text-base font-semibold">
            {title}
          </h2>
          <IconButton label="Close" onClick={onClose}>
            <X size={16} />
          </IconButton>
        </div>
      )}
      <div className={cx('min-h-0 flex-1 overflow-y-auto', !bare && 'p-5')}>{children}</div>
      {footer && <div className="flex shrink-0 items-center justify-end gap-2 border-t px-5 py-3">{footer}</div>}
    </dialog>
  )
}
