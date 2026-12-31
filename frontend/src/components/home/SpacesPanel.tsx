import { FilePlus2, Plus } from 'lucide-react'
import { Link } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import type { Space } from '@/lib/types'
import { spaceHref } from '@/lib/utils'
import { EmptyState, Skeleton } from '../ui/Bits'
import { Button } from '../ui/Button'

// Sized by the home page's container: side by side while the rail is stacked below the feed, one column inside it.
const spaceGrid = 'grid grid-cols-1 gap-2 @xl:grid-cols-2 @4xl:grid-cols-1'

export function SpacesPanel() {
  const { user } = useApp()
  const { spaces, openDialog } = useWiki()
  const newSpace = () => openDialog({ type: 'space' })

  return (
    <section aria-labelledby="home-spaces">
      <div className="mb-3 flex h-7 items-center justify-between">
        <h2 id="home-spaces" className="text-base font-semibold">Spaces</h2>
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
