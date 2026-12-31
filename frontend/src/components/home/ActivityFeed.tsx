import { BookmarkX, FileText, ListFilter, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { guestRecents } from '@/lib/guestRecents'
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
  label: string
  /** For narrow screens. */
  short: string
  verb: string
  empty: string
  time: (p: PageSummary) => string | undefined
}

const TABS: Record<Tab, TabInfo> = {
  recentlyVisited: {
    label: 'Recently visited',
    short: 'Visited',
    verb: 'Visited',
    empty: 'Pages you open will be listed here.',
    time: (p) => p.viewedAt,
  },
  recentlyWorkedOn: {
    label: 'Recently worked on',
    short: 'Worked on',
    verb: 'Last edited by you',
    empty: 'Pages you create or edit will be listed here.',
    time: (p) => p.workedAt,
  },
  savedForLater: {
    label: 'Saved for later',
    short: 'Saved',
    verb: 'Saved',
    empty: 'Use the bookmark button on a page to save it for later.',
    time: (p) => p.bookmarkedAt,
  },
  recentlyUpdated: {
    label: 'Recently updated',
    short: 'Updated',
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
  const [picked, setPicked] = useState<Tab | null>(null)
  const [expanded, setExpanded] = useState(false)
  const [filter, setFilter] = useState('')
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

  const tabs: Tab[] = user
    ? ['recentlyVisited', 'recentlyWorkedOn', 'savedForLater']
    : recent?.recentlyVisited.length
      ? ['recentlyUpdated', 'recentlyVisited']
      : ['recentlyUpdated']
  const tab = picked && tabs.includes(picked) ? picked : tabs[0]
  const { verb, empty, time } = TABS[tab]
  const pages = recent?.[tab]
  const savedCount = recent?.savedForLater.length ?? 0

  const query = filter.trim().toLowerCase()
  const matches = query
    ? pages?.filter((p) => p.title.toLowerCase().includes(query) || p.spaceName?.toLowerCase().includes(query))
    : pages
  // The filter looks at everything that was loaded, not only at the rows on screen.
  const limited = !query && !expanded && !!matches && matches.length > SHOWN
  const rows = limited ? matches.slice(0, SHOWN) : matches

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

  return (
    <section aria-labelledby="home-activity">
      <h2 id="home-activity" className="mb-1 flex h-7 items-center text-base font-semibold">
        {user ? 'My work' : 'Recent activity'}
      </h2>
      {/* Without room for both, wrap-reverse puts the filter above, so the tabs stay on the line. */}
      <div className="mb-4 flex flex-wrap-reverse items-center gap-x-4 border-b">
        <div role="tablist" aria-label="Lists of pages" className="-mb-px flex">
          {tabs.map((t) => (
            <button
              key={t}
              type="button"
              role="tab"
              id={`home-tab-${t}`}
              aria-selected={tab === t}
              aria-controls="home-pages"
              onClick={() => {
                setPicked(t)
                setExpanded(false)
              }}
              className={cx(
                'flex items-center gap-1.5 border-b-2 px-2.5 py-2 font-medium whitespace-nowrap',
                tab === t ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink',
              )}
            >
              <span className="@max-lg:hidden">{TABS[t].label}</span>
              <span className="@lg:hidden">{TABS[t].short}</span>
              {t === 'savedForLater' && savedCount > 0 && (
                <span className="rounded-full bg-sunken px-1.5 text-xs leading-[1.125rem] text-muted tabular-nums">
                  {savedCount}
                </span>
              )}
            </button>
          ))}
        </div>
        <FilterInput value={filter} onChange={setFilter} />
      </div>
      <div role="tabpanel" id="home-pages" aria-labelledby={`home-tab-${tab}`}>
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
          <div className="space-y-5">
            {groupByTime(rows, time).map((group) => (
              <section key={group.label}>
                <h3 className="mb-1 px-2 text-xs font-semibold text-muted">{group.label}</h3>
                <ul>
                  {group.items.map((p) => (
                    <PageRow
                      key={p.id}
                      page={p}
                      verb={verb}
                      at={time(p)}
                      onUnsave={tab === 'savedForLater' ? () => void unsave(p) : undefined}
                    />
                  ))}
                </ul>
              </section>
            ))}
            {limited && (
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
    <li className="group flex h-8 items-center rounded-md hover:bg-sunken">
      <Link
        to={page.spaceSlug ? pageHref(page.spaceSlug, page.slug) : permalink(page.id)}
        className="flex h-full min-w-0 flex-1 items-center gap-2.5 rounded-md px-2"
      >
        <FileText size={15} className="shrink-0 text-faint" />
        <span className="min-w-0 flex-1 truncate font-medium group-hover:text-accent">{page.title}</span>
        <span className="max-w-[35%] shrink-0 truncate text-[13px] text-muted @max-lg:hidden">{page.spaceName}</span>
        <time
          dateTime={at}
          title={`${verb} ${fullDate(at)}${verb === 'Updated' && page.updatedByName ? ` by ${page.updatedByName}` : ''}`}
          className="w-24 shrink-0 text-right text-[13px] text-faint @max-lg:w-auto"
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
          className="mr-0.5 group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:hover)]:opacity-0"
        >
          <BookmarkX size={15} />
        </IconButton>
      )}
    </li>
  )
}
