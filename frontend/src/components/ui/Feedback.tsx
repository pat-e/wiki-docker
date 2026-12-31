import { CircleAlert, CircleCheck, X } from 'lucide-react'
import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react'
import { errorMessage } from '@/lib/api'
import { cx } from '@/lib/utils'
import { Button, IconButton } from './Button'
import { Modal } from './Modal'

interface ConfirmOptions {
  title: string
  body: ReactNode
  confirmLabel: string
  cancelLabel?: string
  danger?: boolean
  /** The user must type this text before confirming. */
  requireText?: string
}

interface ToastAction {
  label: string
  onClick: () => void
}

interface Feedback {
  toast: (message: string, action?: ToastAction) => void
  toastError: (err: unknown) => void
  confirm: (options: ConfirmOptions) => Promise<boolean>
}

const FeedbackContext = createContext<Feedback | null>(null)

export function useFeedback(): Feedback {
  const ctx = useContext(FeedbackContext)
  if (!ctx) throw new Error('useFeedback must be used inside FeedbackProvider')
  return ctx
}

interface Toast {
  id: number
  message: string
  error: boolean
  action?: ToastAction
}

export function FeedbackProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const [pending, setPending] = useState<(ConfirmOptions & { resolve: (ok: boolean) => void }) | null>(null)
  const nextId = useRef(0)

  const dismiss = useCallback((id: number) => setToasts((t) => t.filter((x) => x.id !== id)), [])

  const push = useCallback(
    (message: string, error: boolean, action?: ToastAction) => {
      const id = nextId.current++
      setToasts((t) => [...t.slice(-3), { id, message, error, action }])
      setTimeout(() => dismiss(id), error || action ? 7000 : 3000)
    },
    [dismiss],
  )

  const value = useMemo<Feedback>(
    () => ({
      toast: (m, action) => push(m, false, action),
      toastError: (e) => push(errorMessage(e), true),
      confirm: (options) => new Promise((resolve) => setPending({ ...options, resolve })),
    }),
    [push],
  )

  const answer = (ok: boolean) => {
    pending?.resolve(ok)
    setPending(null)
  }

  return (
    <FeedbackContext.Provider value={value}>
      {children}
      {pending && <ConfirmDialog options={pending} onAnswer={answer} />}
      <div aria-live="polite" className="pointer-events-none fixed right-4 bottom-4 z-[60] flex flex-col items-end gap-2">
        {toasts.map((t) => (
          <div
            key={t.id}
            role={t.error ? 'alert' : 'status'}
            className="pointer-events-auto flex max-w-sm items-start gap-2.5 rounded-lg border bg-raised py-2 pr-2 pl-3 shadow-pop"
          >
            <span className={cx('mt-1 shrink-0', t.error ? 'text-danger' : 'text-public')}>
              {t.error ? <CircleAlert size={16} /> : <CircleCheck size={16} />}
            </span>
            <span className="min-w-0 flex-1 py-0.5 break-words">{t.message}</span>
            {t.action && (
              <button
                type="button"
                className="shrink-0 rounded px-1 py-0.5 font-medium text-accent hover:underline"
                onClick={() => {
                  dismiss(t.id)
                  t.action?.onClick()
                }}
              >
                {t.action.label}
              </button>
            )}
            <IconButton label="Dismiss" size="xs" onClick={() => dismiss(t.id)}>
              <X size={13} />
            </IconButton>
          </div>
        ))}
      </div>
    </FeedbackContext.Provider>
  )
}

function ConfirmDialog({ options, onAnswer }: { options: ConfirmOptions; onAnswer: (ok: boolean) => void }) {
  const [typed, setTyped] = useState('')
  const blocked = options.requireText !== undefined && typed.trim() !== options.requireText.trim()
  return (
    <Modal title={options.title} onClose={() => onAnswer(false)} width="max-w-md">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!blocked) onAnswer(true)
        }}
      >
        <div className="text-muted">{options.body}</div>
        {options.requireText !== undefined && (
          <label className="mt-4 block">
            <span className="mb-1 block text-[13px]">
              Type <strong className="font-semibold">{options.requireText}</strong> to confirm
            </span>
            <input className="field" value={typed} onChange={(e) => setTyped(e.target.value)} autoFocus />
          </label>
        )}
        <div className="mt-5 flex justify-end gap-2">
          <Button onClick={() => onAnswer(false)}>{options.cancelLabel ?? 'Cancel'}</Button>
          <Button
            type="submit"
            variant={options.danger ? 'danger' : 'primary'}
            disabled={blocked}
            autoFocus={options.requireText === undefined}
          >
            {options.confirmLabel}
          </Button>
        </div>
      </form>
    </Modal>
  )
}
