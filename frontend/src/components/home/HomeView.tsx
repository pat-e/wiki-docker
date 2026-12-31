import { FilePlus2, Plus } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { guestRecents } from '@/lib/guestRecents'
import { usePageColumn } from '@/lib/pageWidth'
import type { PageSummary } from '@/lib/types'
import { fullDate, pageHref, permalink, relativeTime, spaceHref } from '@/lib/utils'
import { EmptyState, Skeleton, VisibilityBadge } from '../ui/Bits'
import { Button } from '../ui/Button'

const SHOWN = 6

export function HomeView() {
  const { user, settings } = useApp()
  const { spaces, revision, openDialog } = useWiki()
  const [recent, setRecent] = useState<{ visited: PageSummary[]; updated: PageSummary[] } | null>(null)
  const [error, setError] = useState('')
  const column = usePageColumn('max-w-5xl')

  useEffect(() => {
    document.title = settings.siteTitle
  }, [settings.siteTitle])

  useEffect(() => {
    let stale = false
    api.recent().then(
      (r) => {
        if (stale) return
        setRecent({ visited: user ? r.recentlyVisited : guestRecents(), updated: r.recentlyUpdated })
        setError('')
      },
      (err) => !stale && setError(errorMessage(err)),
    )
    return () => {
      stale = true
    }
  }, [user, revision])

  return (
    <div className={column}>
      <div className="mb-8 flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{settings.siteTitle}</h1>
        {user && spaces && spaces.length > 0 && (
          <Button variant="primary" onClick={() => openDialog({ type: 'new-page' })}>
            <FilePlus2 size={15} /> New page
          </Button>
        )}
      </div>

      {error ? (
        <p role="alert" className="rounded-md bg-danger-soft px-3 py-2 text-danger">
          {error}
        </p>
      ) : (
        <div className="grid gap-x-10 gap-y-8 md:grid-cols-2">
          <Section title="Recently visited">
            <PageList
              pages={recent?.visited}
              time={(p) => ({ verb: 'Visited', at: p.viewedAt })}
              empty="Pages you open will be listed here."
            />
          </Section>
          <Section title="Recently updated">
            <PageList pages={recent?.updated} time={(p) => ({ verb: 'Updated', at: p.updatedAt })} empty="No pages yet." />
          </Section>
        </div>
      )}

      <div className="mt-12">
        <Section
          title="Spaces"
          action={
            user && (
              <Button size="sm" variant="ghost" onClick={() => openDialog({ type: 'space' })}>
                <Plus size={14} /> New space
              </Button>
            )
          }
        >
          {!spaces ? (
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <Skeleton className="h-24" />
              <Skeleton className="h-24" />
            </div>
          ) : spaces.length === 0 ? (
            <EmptyState
              title={user ? 'Create your first space' : 'Nothing public yet'}
              action={
                user && (
                  <Button variant="primary" onClick={() => openDialog({ type: 'space' })}>
                    New space
                  </Button>
                )
              }
            >
              {user ? 'A space groups related pages, such as one per project or topic.' : 'Sign in to see pages for members.'}
            </EmptyState>
          ) : (
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {spaces.map((s) => (
                <li key={s.id} className="group relative rounded-lg border p-4 hover:border-line-strong hover:bg-sidebar">
                  <div className="flex items-start gap-3">
                    <span className="text-2xl leading-none">{s.icon}</span>
                    <div className="min-w-0 flex-1">
                      <Link to={spaceHref(s.slug)} className="font-medium after:absolute after:inset-0 after:rounded-lg">
                        {s.name}
                      </Link>
                      {s.description && <p className="mt-0.5 line-clamp-2 text-[13px] text-muted">{s.description}</p>}
                      <p className="mt-1.5 text-xs text-muted">
                        {s.pageCount ?? 0} {s.pageCount === 1 ? 'page' : 'pages'}
                      </p>
                    </div>
                    {user && (
                      <button
                        type="button"
                        aria-label={`New page in ${s.name}`}
                        title="New page"
                        onClick={() => openDialog({ type: 'new-page', spaceId: s.id, parentId: null })}
                        className="relative z-10 grid size-7 place-items-center rounded-md text-muted hover:bg-sunken hover:text-ink"
                      >
                        <FilePlus2 size={15} />
                      </button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Section>
      </div>
    </div>
  )
}

function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section>
      <div className="mb-2 flex h-7 items-center justify-between">
        <h2 className="text-base font-semibold">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  )
}

function PageList({
  pages,
  time,
  empty,
}: {
  pages: PageSummary[] | undefined
  time: (p: PageSummary) => { verb: string; at?: string }
  empty: string
}) {
  if (!pages) {
    return (
      <div className="space-y-3 pt-2">
        <Skeleton className="h-10" />
        <Skeleton className="h-10" />
        <Skeleton className="h-10" />
      </div>
    )
  }
  if (pages.length === 0) return <p className="py-3 text-muted">{empty}</p>
  return (
    <ul className="divide-y border-y">
      {pages.slice(0, SHOWN).map((p) => {
        const { verb, at } = time(p)
        return (
          <li key={p.id} className="relative flex items-center gap-3 px-1 py-2.5 hover:bg-sidebar">
            <span className="text-lg leading-none" title={p.spaceName}>
              {p.spaceIcon}
            </span>
            <div className="min-w-0 flex-1">
              <Link
                to={p.spaceSlug ? pageHref(p.spaceSlug, p.slug) : permalink(p.id)}
                className="block truncate font-medium after:absolute after:inset-0"
              >
                {p.title}
              </Link>
              <p className="truncate text-[13px] text-muted">
                {p.spaceName}
                {p.updatedByName && ` · ${p.updatedByName}`}
                {' · '}
                <time dateTime={at} title={`${verb} ${fullDate(at)}`}>
                  {relativeTime(at)}
                </time>
              </p>
            </div>
            <VisibilityBadge value={p.visibility} />
          </li>
        )
      })}
    </ul>
  )
}
