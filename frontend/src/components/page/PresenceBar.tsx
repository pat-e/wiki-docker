import type { CollabState } from '@/editor/collabProvider'
import { cx, initials } from '@/lib/utils'

const MAX_SHOWN = 5

const STATUS = {
  connecting: { label: 'Connecting', dot: 'bg-faint', hint: 'Joining the live session' },
  live: { label: 'Live', dot: 'bg-public', hint: 'Everyone editing this page sees changes right away' },
  reconnecting: {
    label: 'Reconnecting',
    dot: 'bg-private animate-pulse',
    hint: 'The connection was lost. Keep writing, your edits are shared once it is back.',
  },
  solo: { label: 'Not live', dot: 'bg-faint', hint: 'Others can’t see your edits until you save' },
} as const

/** Connection status and everyone who has this page open in the editor. */
export function PresenceBar({ status, self, peers }: Pick<CollabState, 'status' | 'self' | 'peers'>) {
  const { label, dot, hint } = STATUS[status]
  // Oneself last: the others are the news.
  const ordered = [...peers.filter((p) => p.id !== self), ...peers.filter((p) => p.id === self)]
  const shown = ordered.length > MAX_SHOWN ? ordered.slice(0, MAX_SHOWN - 1) : ordered
  const hidden = ordered.slice(shown.length)
  return (
    <div className="flex h-7 shrink-0 items-center gap-1.5 rounded-full border bg-sidebar px-2 text-[13px]">
      <span role="status" title={hint} className="inline-flex items-center gap-1.5 text-muted">
        <span aria-hidden className={cx('size-2 rounded-full', dot)} />
        {label}
      </span>
      {ordered.length > 0 && (
        <ul aria-label="Editing now" className="flex items-center gap-1 border-l pl-1.5">
          {shown.map((p) => {
            const name = p.id === self ? `${p.name} (you)` : p.name
            return (
              <li key={p.id} title={name} className="flex items-center gap-1">
                <span
                  aria-hidden
                  style={{ backgroundColor: p.color }}
                  className="inline-flex size-5 items-center justify-center rounded-full text-[10px] font-semibold text-white"
                >
                  {initials(p.name)}
                </span>
                <span className={cx('max-w-28 truncate', p.id === self || peers.length > 3 ? 'sr-only' : 'max-md:sr-only')}>
                  {name}
                </span>
              </li>
            )
          })}
          {hidden.length > 0 && (
            <li title={hidden.map((p) => p.name).join(', ')} className="text-xs text-muted">
              +{hidden.length}
            </li>
          )}
        </ul>
      )}
    </div>
  )
}
