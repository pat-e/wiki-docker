import type { ReactNode } from 'react'
import type { Visibility } from '@/lib/types'
import { cx, initials } from '@/lib/utils'
import { VISIBILITY } from '@/lib/visibility'

export function VisibilityBadge({ value, onClick }: { value: Visibility; onClick?: () => void }) {
  const { label, hint, icon: Icon, className } = VISIBILITY[value]
  const classes = cx('inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-xs font-medium', className)
  const content = (
    <>
      <Icon size={12} />
      {label}
    </>
  )
  return onClick ? (
    <button type="button" onClick={onClick} title={`${hint}. Click to change access.`} className={cx(classes, 'hover:brightness-95 dark:hover:brightness-125')}>
      {content}
    </button>
  ) : (
    <span title={hint} className={classes}>
      {content}
    </span>
  )
}

/** Marks only the exceptions; "Members" is the normal state and stays unmarked. */
export function VisibilityGlyph({ value, size = 12 }: { value: Visibility; size?: number }) {
  if (value === 'authenticated') return null
  const { label, icon: Icon } = VISIBILITY[value]
  return (
    <span title={label} className={cx('shrink-0', value === 'private' ? 'text-private' : 'text-faint')}>
      <Icon size={size} aria-label={label} />
    </span>
  )
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cx('animate-pulse rounded bg-sunken', className)} />
}

export function EmptyState({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="rounded-lg border border-dashed border-line-strong px-6 py-8 text-center">
      <p className="font-medium">{title}</p>
      {children && <p className="mx-auto mt-1 max-w-md text-muted">{children}</p>}
      {action && <div className="mt-4 flex justify-center">{action}</div>}
    </div>
  )
}

export const Kbd = ({ children }: { children: ReactNode }) => (
  <kbd className="rounded border bg-canvas px-1 py-px font-mono text-[11px] text-faint">{children}</kbd>
)

export function Avatar({ name }: { name: string }) {
  return (
    <span aria-hidden className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-accent-soft text-[11px] font-semibold text-accent">
      {initials(name)}
    </span>
  )
}
