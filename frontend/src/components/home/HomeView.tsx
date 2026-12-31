import { FilePlus2, FileText, Plus } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { guestRecents } from '@/lib/guestRecents'
import { usePageColumn } from '@/lib/pageWidth'
import { groupByTime } from '@/lib/timeBuckets'
import type { PageSummary, Space } from '@/lib/types'
import { cx, fullDate, pageHref, permalink, relativeTime, spaceHref } from '@/lib/utils'
import { EmptyState, Skeleton } from '../ui/Bits'
import { Button } from '../ui/Button'

/** Rows shown before "Show more". */
const SHOWN = 12

type Tab = 'visited' | 'updated'

const TABS: Record<Tab, { label: string; verb: string; empty: string; time: (p: PageSummary) => string | undefined }> = {
  visited: {
    label: 'Recently visited',
    verb: 'Visited',
    empty: 'Pages you open will be listed here.',
    time: (p) => p.viewedAt,
  },
  updated: { label: 'Recently updated', verb: 'Updated', empty: 'No pages yet.', time: (p) => p.updatedAt },
}

export function HomeView() {
  const { user, settings } = useApp()
  const { spaces, openDialog } = useWiki()
  const column = usePageColumn('max-w-5xl')

  useEffect(() => {
    document.title = settings.siteTitle
  }, [settings.siteTitle])

  return (
    <div className={column}>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{settings.siteTitle}</h1>
        {user && spaces && spaces.length > 0 && (
          <Button variant="primary" onClick={() => openDialog({ type: 'new-page' })}>
            <FilePlus2 size={15} /> New page
          </Button>
        )}
      </div>
      <RecentPages />
      <Spaces />
    </div>
  )
}

function RecentPages() {
  const { user } = useApp()
  const { revision } = useWiki()
  const [recent, setRecent] = useState<Record<Tab, PageSummary[]> | null>(null)
  const [error, setError] = useState('')
  const [picked, setPicked] = useState<Tab | null>(null)
  const [expanded, setExpanded] = useState(false)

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

  // A guest's history only exists in this browser, so there may be nothing to show.
  const tabs: Tab[] = user || recent?.visited.length ? ['visited', 'updated'] : ['updated']
  const tab = picked && tabs.includes(picked) ? picked : tabs[0]
  const { verb, empty, time } = TABS[tab]
  const pages = recent?.[tab]

  return (
    <section>
      <div role="tablist" aria-label="Recent pages" className="mb-4 flex gap-1 border-b">
        {tabs.map((t) => (
          <button
            key={t}
            type="button"
            role="tab"
            id={`recent-tab-${t}`}
            aria-selected={tab === t}
            aria-controls="recent-pages"
            onClick={() => {
              setPicked(t)
              setExpanded(false)
            }}
            className={cx(
              '-mb-px border-b-2 px-3 py-2 font-medium',
              tab === t ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink',
            )}
          >
            {TABS[t].label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="recent-pages" aria-labelledby={`recent-tab-${tab}`}>
        {error ? (
          <p role="alert" className="rounded-md bg-danger-soft px-3 py-2 text-danger">
            {error}
          </p>
        ) : !pages ? (
          <div className="space-y-2 px-2">
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-6" />
            <Skeleton className="h-6" />
            <Skeleton className="h-6" />
          </div>
        ) : pages.length === 0 ? (
          <p className="px-2 py-2 text-muted">{empty}</p>
        ) : (
          <div className="space-y-5">
            {groupByTime(expanded ? pages : pages.slice(0, SHOWN), time).map((group) => (
              <section key={group.label}>
                <h2 className="mb-1 px-2 text-xs font-semibold text-muted">{group.label}</h2>
                <ul>
                  {group.items.map((p) => (
                    <PageRow key={p.id} page={p} verb={verb} at={time(p)} />
                  ))}
                </ul>
              </section>
            ))}
            {!expanded && pages.length > SHOWN && (
              <Button size="sm" variant="ghost" onClick={() => setExpanded(true)}>
                Show {pages.length - SHOWN} more
              </Button>
            )}
          </div>
        )}
      </div>
    </section>
  )
}

function PageRow({ page, verb, at }: { page: PageSummary; verb: string; at?: string }) {
  return (
    <li>
      <Link
        to={page.spaceSlug ? pageHref(page.spaceSlug, page.slug) : permalink(page.id)}
        className="group flex h-8 items-center gap-2.5 rounded-md px-2 hover:bg-sunken"
      >
        <FileText size={15} className="shrink-0 text-faint" />
        <span className="min-w-0 flex-1 truncate font-medium group-hover:text-accent">{page.title}</span>
        <span className="max-w-[35%] shrink-0 truncate text-[13px] text-muted max-sm:hidden">{page.spaceName}</span>
        <time
          dateTime={at}
          title={`${verb} ${fullDate(at)}${verb === 'Updated' && page.updatedByName ? ` by ${page.updatedByName}` : ''}`}
          className="w-28 shrink-0 text-right text-[13px] text-faint max-sm:w-auto"
        >
          {relativeTime(at)}
        </time>
      </Link>
    </li>
  )
}

const spaceGrid = 'grid gap-2 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4'

function Spaces() {
  const { user } = useApp()
  const { spaces, openDialog } = useWiki()
  const newSpace = () => openDialog({ type: 'space' })

  return (
    <section className="mt-10">
      <div className="mb-3 flex h-7 items-center justify-between">
        <h2 className="text-base font-semibold">Spaces</h2>
        {user && (
          <Button size="sm" variant="ghost" onClick={newSpace}>
            <Plus size={14} /> New space
          </Button>
        )}
      </div>
      {!spaces ? (
        <div className={spaceGrid}>
          <Skeleton className="h-14" />
          <Skeleton className="h-14" />
        </div>
      ) : spaces.length === 0 ? (
        <EmptyState
          title={user ? 'Create your first space' : 'Nothing public yet'}
          action={
            user && (
              <Button variant="primary" onClick={newSpace}>
                New space
              </Button>
            )
          }
        >
          {user ? 'A space groups related pages, such as one per project or topic.' : 'Sign in to see pages for members.'}
        </EmptyState>
      ) : (
        <ul className={spaceGrid}>
          {spaces.map((s) => (
            <SpaceCard key={s.id} space={s} canAdd={!!user} />
          ))}
        </ul>
      )}
    </section>
  )
}

function SpaceCard({ space, canAdd }: { space: Space; canAdd: boolean }) {
  const { openDialog } = useWiki()
  const count = space.pageCount ?? 0
  return (
    <li className="group relative flex items-center gap-3 rounded-lg border px-3 py-2.5 hover:border-line-strong hover:bg-sidebar">
      <span className="text-xl leading-none">{space.icon}</span>
      <div className="min-w-0 flex-1">
        <Link to={spaceHref(space.slug)} className="block truncate font-medium after:absolute after:inset-0 after:rounded-lg">
          {space.name}
        </Link>
        <p className="truncate text-[13px] text-muted" title={space.description || undefined}>
          {count} {count === 1 ? 'page' : 'pages'}
          {space.description && ` · ${space.description}`}
        </p>
      </div>
      {canAdd && (
        <button
          type="button"
          aria-label={`New page in ${space.name}`}
          title="New page"
          onClick={() => openDialog({ type: 'new-page', spaceId: space.id, parentId: null })}
          // Touch screens can't hover, so there it always shows.
          className="relative z-10 grid size-7 shrink-0 place-items-center rounded-md text-muted transition-opacity group-hover:opacity-100 hover:bg-sunken hover:text-ink focus-visible:opacity-100 [@media(hover:hover)]:opacity-0"
        >
          <FilePlus2 size={15} />
        </button>
      )}
    </li>
  )
}
