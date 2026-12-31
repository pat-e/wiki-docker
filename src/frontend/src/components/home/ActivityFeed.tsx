import { BookmarkX, FileText, ListFilter, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { guestRecents } from '@/lib/guestRecents'
import { currentWork } from '@/lib/myWork'
import { groupByTime } from '@/lib/timeBuckets'
import type { PageSummary, RecentData } from '@/lib/types'
import { cx, fullDate, pageHref, permalink, relativeTime } from '@/lib/utils'
import { Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'

/** Rows shown before "Show more". */
const SHOWN = 12

type Tab = keyof RecentData

interface TabInfo {
  column: string
  verb: string
  empty: string
  time: (p: PageSummary) => string | undefined
}

const TABS: Record<Tab, TabInfo> = {
  recentlyVisited: {
    column: 'Last visited',
    verb: 'Visited',
    empty: 'Pages you open will be listed here.',
    time: (p) => p.viewedAt,
  },
  recentlyWorkedOn: {
    column: 'Last edited',
    verb: 'Last edited by you',
    empty: 'Pages you create or edit will be listed here.',
    time: (p) => p.workedAt,
  },
  savedForLater: {
    column: 'Saved',
    verb: 'Saved',
    empty: 'Use the bookmark button on a page to save it for later.',
    time: (p) => p.bookmarkedAt,
  },
  recentlyUpdated: {
    column: 'Last edited',
    verb: 'Updated',
    empty: 'No pages yet.',
    time: (p) => p.updatedAt,
  },
}

/** "My work" for members, recent changes for guests. */
export function ActivityFeed() {
  const { user } = useApp()
  const { revision } = useWiki()
  const { toast, toastError } = useFeedback()
  const [recent, setRecent] = useState<RecentData | null>(null)
  const [error, setError] = useState('')
  const work = currentWork(useLocation().search)
  const [guestHistory, setGuestHistory] = useState(false)
  const [reload, setReload] = useState(0)

  useEffect(() => {
    let stale = false
    api.recent().then(
      (r) => {
        if (stale) return
        // A guest's history only exists in this browser.
        setRecent(user ? r : { ...r, recentlyVisited: guestRecents() })
        setError('')
      },
      (err) => !stale && setError(errorMessage(err)),
    )
    return () => {
      stale = true
    }
  }, [user, revision, reload])

  const unsave = async (page: PageSummary) => {
    setRecent((r) => r && { ...r, savedForLater: r.savedForLater.filter((p) => p.id !== page.id) })
    try {
      await api.unbookmarkPage(page.id)
      toast(`Removed “${page.title}” from Saved for later`)
    } catch (err) {
      toastError(err)
      setReload((n) => n + 1)
    }
  }

  const hasHistory = !user && !!recent?.recentlyVisited.length
  const tab = user ? work.list : hasHistory && guestHistory ? 'recentlyVisited' : 'recentlyUpdated'
  return (
    <PageList
      key={tab}
      tab={tab}
      title={user ? work.label : tab === 'recentlyVisited' ? 'Recently visited' : 'Recently updated'}
      pages={recent?.[tab]}
      error={error}
      onUnsave={tab === 'savedForLater' ? unsave : undefined}
      toggleHistory={hasHistory ? () => setGuestHistory(!guestHistory) : undefined}
    />
  )
}

interface PageListProps {
  tab: Tab
  title: string
  pages?: PageSummary[]
  error: string
  onUnsave?: (page: PageSummary) => void
  toggleHistory?: () => void
}

function PageList({ tab, title, pages, error, onUnsave, toggleHistory }: PageListProps) {
  const [expanded, setExpanded] = useState(false)
  const [filter, setFilter] = useState('')
  const { column, verb, empty, time } = TABS[tab]
  const query = filter.trim().toLowerCase()
  const matches = query
    ? pages?.filter((p) => p.title.toLowerCase().includes(query) || p.spaceName?.toLowerCase().includes(query))
    : pages
  // The filter looks at everything that was loaded, not only at the rows on screen.
  const limited = !query && !expanded && !!matches && matches.length > SHOWN
  const rows = limited ? matches.slice(0, SHOWN) : matches

  return (
    <section aria-labelledby="home-activity" className="@container">
      <div className="mb-3 flex flex-wrap items-center gap-x-4">
        <h2 id="home-activity" className="text-base font-semibold">{title}</h2>
        <FilterInput value={filter} onChange={setFilter} />
      </div>
      {toggleHistory && (
        <Button size="sm" variant="ghost" onClick={toggleHistory}>
          {tab === 'recentlyVisited' ? 'Recently updated' : 'Recently visited'}
        </Button>
      )}
      <div>
        <p role="status" className={cx('px-2 text-[13px] text-muted', query && !!pages?.length && 'mb-3')}>
          {query &&
            !!pages?.length &&
            (matches?.length ? `Showing ${matches.length} ${matches.length === 1 ? 'result' : 'results'}` : 'No matching pages')}
        </p>
        {error ? (
          <p role="alert" className="rounded-md bg-danger-soft px-3 py-2 text-danger">
            {error}
          </p>
        ) : !pages || !rows ? (
          <div className="space-y-2 px-2">
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-6" />
            <Skeleton className="h-6" />
            <Skeleton className="h-6" />
          </div>
        ) : pages.length === 0 ? (
          <p className="px-2 py-2 text-muted">{empty}</p>
        ) : (
          // One set of column tracks for the header and every group; the rows inside use them as subgrids.
          <div
            className={cx(
              'grid gap-y-5',
              onUnsave
                ? 'grid-cols-[minmax(0,1fr)_max-content_max-content_1.875rem] @max-[380px]:grid-cols-[minmax(0,1fr)_max-content_1.875rem]'
                : 'grid-cols-[minmax(0,1fr)_max-content_max-content] @max-[380px]:grid-cols-[minmax(0,1fr)_max-content]',
            )}
          >
            {!!rows.length && (
              <div className="col-span-full grid grid-cols-subgrid border-b pb-2 text-xs font-medium whitespace-nowrap text-muted @max-[380px]:hidden">
                <span className="px-2">Page</span>
                <span className="px-2">Space</span>
                <span className="px-2 text-right">{column}</span>
              </div>
            )}
            {groupByTime(rows, time).map((group) => (
              <section key={group.label} className="col-span-full grid grid-cols-subgrid">
                <h3 className="col-span-full mb-1 px-2 text-xs font-semibold text-muted">{group.label}</h3>
                <ul className="col-span-full grid grid-cols-subgrid">
                  {group.items.map((p) => (
                    <PageRow
                      key={p.id}
                      page={p}
                      verb={verb}
                      at={time(p)}
                      onUnsave={onUnsave ? () => onUnsave(p) : undefined}
                    />
                  ))}
                </ul>
              </section>
            ))}
            {limited && (
              <Button size="sm" variant="ghost" className="col-span-full justify-self-start" onClick={() => setExpanded(true)}>
                Show {pages.length - SHOWN} more
              </Button>
            )}
          </div>
        )}
      </div>
    </section>
  )
}

function FilterInput({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const input = useRef<HTMLInputElement>(null)
  const clear = () => {
    onChange('')
    input.current?.focus()
  }
  return (
    <div className="relative my-1 ml-auto max-w-56 min-w-0 flex-[1_1_7.5rem] @max-lg:max-w-none @max-lg:basis-full">
      <ListFilter size={14} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-faint" />
      <input
        ref={input}
        className="field h-8 px-8"
        aria-label="Filter pages by title or space"
        placeholder="Filter"
        autoComplete="off"
        spellCheck={false}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && value) clear()
        }}
      />
      {value && (
        <IconButton label="Clear filter" size="xs" className="absolute top-1 right-1" onClick={clear}>
          <X size={13} />
        </IconButton>
      )}
    </div>
  )
}

function PageRow({ page, verb, at, onUnsave }: { page: PageSummary; verb: string; at?: string; onUnsave?: () => void }) {
  return (
    <li className="group col-span-full grid h-8 grid-cols-subgrid items-center rounded-md hover:bg-sunken">
      <Link
        to={page.spaceSlug ? pageHref(page.spaceSlug, page.slug) : permalink(page.id)}
        className={cx('grid h-full grid-cols-subgrid items-center rounded-md', onUnsave ? 'col-[1/-2]' : 'col-span-full')}
      >
        <span className="flex min-w-0 items-center gap-2.5 px-2">
          <FileText size={15} className="shrink-0 text-faint" />
          <span className="min-w-0 truncate font-medium group-hover:text-accent">{page.title}</span>
        </span>
        {/* The maximum only guards the title column against an absurdly long space name. */}
        <span className="max-w-44 truncate px-2 text-[13px] text-muted @max-[380px]:hidden">{page.spaceName}</span>
        <time
          dateTime={at}
          title={`${verb} ${fullDate(at)}${verb === 'Updated' && page.updatedByName ? ` by ${page.updatedByName}` : ''}`}
          className="px-2 text-right text-[13px] whitespace-nowrap text-faint"
        >
          {relativeTime(at)}
        </time>
      </Link>
      {onUnsave && (
        <IconButton
          label="Remove from Saved for later"
          size="sm"
          onClick={onUnsave}
          // Touch screens can't hover, so there it always shows.
          className="group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:hover)]:opacity-0"
        >
          <BookmarkX size={15} />
        </IconButton>
      )}
    </li>
  )
}
