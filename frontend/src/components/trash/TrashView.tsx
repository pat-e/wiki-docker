import { RotateCcw, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { usePageColumn } from '@/lib/pageWidth'
import type { TrashItem } from '@/lib/types'
import { fullDate, pageHref, permalink, relativeTime } from '@/lib/utils'
import { Problem } from '../page/PageProblem'
import { EmptyState, Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'

const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : 's'}`

export function TrashView() {
  const { user, setLoginOpen } = useApp()
  if (user) return <Trash />
  return (
    <Problem
      title="Sign in to open the recycle bin"
      action={
        <Button variant="primary" onClick={() => setLoginOpen(true)}>
          Sign in
        </Button>
      }
    >
      Deleted pages can be restored by people who may edit them.
    </Problem>
  )
}

function Trash() {
  const { user, settings } = useApp()
  const { revision, refresh } = useWiki()
  const { confirm, toast, toastError } = useFeedback()
  const navigate = useNavigate()
  const column = usePageColumn('max-w-5xl')
  const [trash, setTrash] = useState<{ items: TrashItem[]; retentionDays: number } | null>(null)
  const [error, setError] = useState('')
  /** What is being changed: the ID of an item, or "all". */
  const [busy, setBusy] = useState<string | null>(null)
  const items = trash?.items
  // The server's answer is fresher than the settings, which were loaded with the app.
  const retention = trash?.retentionDays ?? settings.trashRetentionDays

  useEffect(() => {
    document.title = `Recycle bin · ${settings.siteTitle}`
  }, [settings.siteTitle])

  useEffect(() => {
    let stale = false
    api.trash().then(
      (r) => {
        if (stale) return
        setTrash(r)
        setError('')
        setBusy(null)
      },
      (err) => {
        if (stale) return
        setError(errorMessage(err))
        setBusy(null)
      },
    )
    return () => {
      stale = true
    }
  }, [revision, settings.trashRetentionDays])

  /** Runs a change and reloads the list and the page tree, also after an error: someone else may have been faster. */
  const change = async (key: string, action: () => Promise<void>) => {
    setBusy(key)
    try {
      await action()
    } catch (err) {
      toastError(err)
    }
    refresh()
  }

  const restore = (item: TrashItem) =>
    change(item.id, async () => {
      const { page, restored } = await api.restoreTrashed(item.id)
      const href = page.spaceSlug ? pageHref(page.spaceSlug, page.slug) : permalink(page.id)
      toast(`Restored “${page.title}”${restored > 1 ? ` and ${count(restored - 1, 'subpage')}` : ''}`, {
        label: 'Open page',
        onClick: () => navigate(href),
      })
    })

  const remove = async (item: TrashItem) => {
    const ok = await confirm({
      title: 'Delete permanently?',
      body: (
        <>
          <strong className="font-semibold text-ink">{item.title}</strong>
          {item.childCount > 0 && ` and ${count(item.childCount, 'subpage')}`} will be deleted with all attachments and
          version history. This can’t be undone.
        </>
      ),
      confirmLabel: 'Delete permanently',
      danger: true,
    })
    if (!ok) return
    await change(item.id, async () => {
      await api.deleteTrashed(item.id)
      toast(`Permanently deleted “${item.title}”`)
    })
  }

  const empty = async () => {
    const ok = await confirm({
      title: 'Empty the recycle bin?',
      body:
        user?.role === 'admin'
          ? 'All deleted pages of all users will be removed for good, with their attachments and version history. This can’t be undone.'
          : 'All pages listed here will be removed for good, with their subpages, attachments and version history. This can’t be undone.',
      confirmLabel: 'Empty recycle bin',
      danger: true,
    })
    if (!ok) return
    await change('all', async () => {
      const { deleted } = await api.emptyTrash()
      toast(`Permanently deleted ${count(deleted, 'page')}`)
    })
  }

  return (
    <div className={column}>
      <header className="mb-6 flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-tight">Recycle bin</h1>
          <p className="mt-1 text-muted">
            {retention > 0
              ? `Deleted pages are automatically removed after ${count(retention, 'day')}.`
              : 'Deleted pages stay here until you permanently remove them.'}
          </p>
        </div>
        {!!items?.length && (
          <Button className="text-danger" loading={busy === 'all'} disabled={busy !== null} onClick={() => void empty()}>
            {busy !== 'all' && <Trash2 size={14} />} Empty recycle bin
          </Button>
        )}
      </header>

      {error && (
        <p role="alert" className="mb-4 rounded-md bg-danger-soft px-3 py-2 text-danger">
          {error}
        </p>
      )}
      {!items ? (
        !error && (
          <div className="space-y-3">
            <Skeleton className="h-11" />
            <Skeleton className="h-11" />
            <Skeleton className="h-11" />
          </div>
        )
      ) : items.length === 0 ? (
        <EmptyState title="The recycle bin is empty">Pages you delete can be restored from here.</EmptyState>
      ) : (
        <ul className="-mx-2">
          {items.map((item) => (
            <li key={item.id} className="flex items-center gap-3 rounded-md px-2 py-2 hover:bg-sidebar">
              <span aria-hidden className="text-lg leading-none">
                {item.spaceIcon}
              </span>
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-2">
                  <span className="truncate font-medium">{item.title}</span>
                  {item.childCount > 0 && (
                    <span className="shrink-0 rounded bg-sunken px-1.5 py-0.5 text-xs text-muted">
                      +{count(item.childCount, 'subpage')}
                    </span>
                  )}
                </p>
                <p className="text-[13px] text-muted sm:truncate">
                  {item.spaceName}
                  {item.parentTitle && ` · below “${item.parentTitle}”`}
                  {' · '}
                  <time dateTime={item.deletedAt} title={fullDate(item.deletedAt)}>
                    Deleted {relativeTime(item.deletedAt)}
                  </time>
                  {item.deletedByName && ` by ${item.deletedByName}`}
                  {item.expiresAt && (
                    <>
                      {' · '}
                      <time dateTime={item.expiresAt} title={fullDate(item.expiresAt)}>
                        {expiryNote(item.expiresAt)}
                      </time>
                    </>
                  )}
                </p>
              </div>
              <Button
                size="sm"
                aria-label={`Restore ${item.title}`}
                loading={busy === item.id}
                disabled={busy !== null}
                onClick={() => void restore(item)}
              >
                {busy !== item.id && <RotateCcw size={13} />} Restore
              </Button>
              <IconButton
                label={`Delete ${item.title} permanently`}
                size="sm"
                className="hover:text-danger"
                disabled={busy !== null}
                onClick={() => void remove(item)}
              >
                <Trash2 size={15} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function expiryNote(expiresAt: string): string {
  const days = Math.ceil((new Date(expiresAt).getTime() - Date.now()) / 86_400_000)
  return days > 0 ? `Removed for good in ${count(days, 'day')}` : 'About to be removed for good'
}
