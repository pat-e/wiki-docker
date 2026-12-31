import { FilePlus2, Settings2 } from 'lucide-react'
import { useEffect } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { usePageColumn } from '@/lib/pageWidth'
import type { PageTreeNode } from '@/lib/types'
import { cx, relativeTime } from '@/lib/utils'
import { NotFound } from '../page/PageProblem'
import { EmptyState, Skeleton, VisibilityGlyph } from '../ui/Bits'
import { Button } from '../ui/Button'

export function SpaceView() {
  const { spaceSlug } = useParams()
  const { user, settings } = useApp()
  const { spaces, tree, openDialog } = useWiki()
  const space = spaces?.find((s) => s.slug === spaceSlug)
  const column = usePageColumn()

  useEffect(() => {
    if (space) document.title = `${space.name} · ${settings.siteTitle}`
  }, [space, settings.siteTitle])

  if (!spaces) {
    return (
      <div className={column}>
        <Skeleton className="h-9 w-1/2" />
      </div>
    )
  }
  if (!space) return <NotFound what="space" />

  const newPage = () => openDialog({ type: 'new-page', spaceId: space.id, parentId: null })

  return (
    <div className={column}>
      <header className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <h1 className="flex items-center gap-3 text-[2rem] leading-tight font-semibold tracking-[-0.02em]">
            <span>{space.icon}</span> {space.name}
          </h1>
          {space.description && <p className="mt-2 max-w-prose text-base text-muted">{space.description}</p>}
        </div>
        {user && (
          <div className="flex gap-2">
            <Button onClick={() => openDialog({ type: 'space', space })}>
              <Settings2 size={14} /> Settings
            </Button>
            <Button variant="primary" onClick={newPage}>
              <FilePlus2 size={15} /> New page
            </Button>
          </div>
        )}
      </header>
      {!tree ? (
        <div className="space-y-3">
          <Skeleton className="h-6" />
          <Skeleton className="h-6" />
        </div>
      ) : tree.length === 0 ? (
        <EmptyState
          title="This space is empty"
          action={
            user && (
              <Button variant="primary" onClick={newPage}>
                New page
              </Button>
            )
          }
        >
          {user ? 'Add the first page to get started.' : undefined}
        </EmptyState>
      ) : (
        <PageRows nodes={tree} />
      )}
    </div>
  )
}

function PageRows({ nodes, depth = 0 }: { nodes: PageTreeNode[]; depth?: number }) {
  const { hrefFor } = useWiki()
  return (
    <ul className={cx(depth > 0 && 'ml-3 border-l pl-3')}>
      {nodes.map((n) => (
        <li key={n.id}>
          <Link to={hrefFor(n)} className="flex items-center gap-2 rounded-md px-2 py-1.5 hover:bg-sunken">
            <span className={cx('min-w-0 truncate', depth === 0 && 'font-medium')}>{n.title}</span>
            <VisibilityGlyph value={n.visibility} />
            <span className="ml-auto shrink-0 text-xs text-faint">{relativeTime(n.updatedAt)}</span>
          </Link>
          {n.children.length > 0 && <PageRows nodes={n.children} depth={depth + 1} />}
        </li>
      ))}
    </ul>
  )
}
