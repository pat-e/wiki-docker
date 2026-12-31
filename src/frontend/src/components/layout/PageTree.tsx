import { ChevronRight, CornerLeftUp, FileText, Plus } from 'lucide-react'
import { useEffect, useRef, useState, type DragEvent } from 'react'
import { NavLink, useMatch } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, type MovePageBody } from '@/lib/api'
import { useTreeExpand } from '@/lib/treeExpand'
import type { PageTreeNode, Space } from '@/lib/types'
import { ancestorIds, cx, findNode, flattenTree, pageHref, permalink } from '@/lib/utils'
import { VisibilityGlyph } from '../ui/Bits'
import { useFeedback } from '../ui/Feedback'

type DropPos = 'before' | 'inside' | 'after'
interface DropTarget {
  id: string
  pos: DropPos
}

const EXPAND_DELAY = 650

function escapeHtml(s: string) {
  return s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!)
}

/** The rendered parent and siblings. A page whose real parent is hidden from this user is shown at the root. */
function locate(nodes: PageTreeNode[], id: string, parentId: string | null = null): { parentId: string | null; siblings: PageTreeNode[] } | null {
  if (nodes.some((n) => n.id === id)) return { parentId, siblings: nodes }
  for (const n of nodes) {
    const hit = locate(n.children, id, n.id)
    if (hit) return hit
  }
  return null
}

export function PageTree({ space, tree }: { space: Space; tree: PageTreeNode[] }) {
  const { user } = useApp()
  const { refresh, openDialog } = useWiki()
  const { toast, toastError } = useFeedback()
  const activeSlug = useMatch('/s/:spaceSlug/:pageSlug')?.params
  const [expanded, setExpanded] = useState(() => new Set<string>())
  const [dragging, setDragging] = useState<PageTreeNode | null>(null)
  const [drop, setDrop] = useState<DropTarget | 'root' | null>(null)
  const hoverTimer = useRef<{ id: string; timer: number } | null>(null)

  const update = (fn: (set: Set<string>) => void) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      fn(next)
      return next
    })

  // Only the branch of the open page is expanded, and nothing without one. The reader's own toggles stay until
  // another page (or the space overview) is opened, so reloading the tree must not undo them.
  const active = activeSlug?.spaceSlug === space.slug ? activeSlug.pageSlug : undefined
  const expandMode = useTreeExpand()
  const revealed = useRef({ page: '', position: '' })
  useEffect(() => {
    if (!active) {
      if (!revealed.current.page) return
      revealed.current = { page: '', position: '' }
      setExpanded(new Set())
      return
    }
    const node = flattenTree(tree).find((n) => n.node.slug === active)?.node
    // Not in the tree yet: a new or renamed page whose tree is still on its way.
    if (!node) return
    const parents = ancestorIds(tree, node.id)
    const page = `${expandMode}/${node.id}`
    // Includes whether there are subpages, so a page that gets its first one is revealed again.
    const position = [...parents, node.children.length > 0].join('/')
    const samePage = revealed.current.page === page
    if (samePage && revealed.current.position === position) return
    revealed.current = { page, position }
    const below = expandMode === 'all' ? flattenTree(node.children).map((n) => n.node) : []
    const open = [node, ...below].filter((n) => n.children.length > 0).map((n) => n.id)
    // The same page in a new position adds to what is open; another page replaces it.
    setExpanded((prev) => new Set([...(samePage ? prev : []), ...parents, ...open]))
  }, [active, tree, expandMode])

  const clearHover = () => {
    if (hoverTimer.current) clearTimeout(hoverTimer.current.timer)
    hoverTimer.current = null
  }
  const endDrag = () => {
    clearHover()
    setDragging(null)
    setDrop(null)
  }

  const canDropOn = (id: string) => !!dragging && !findNode([dragging], id)

  const onRowDragOver = (e: DragEvent, node: PageTreeNode) => {
    if (!canDropOn(node.id)) {
      setDrop(null)
      clearHover()
      return
    }
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    const box = e.currentTarget.getBoundingClientRect()
    const y = (e.clientY - box.top) / box.height
    const pos: DropPos = y < 0.27 ? 'before' : y > 0.73 ? 'after' : 'inside'
    setDrop((d) => (d && d !== 'root' && d.id === node.id && d.pos === pos ? d : { id: node.id, pos }))

    if (pos !== 'inside' || node.children.length === 0 || expanded.has(node.id)) {
      clearHover()
    } else if (hoverTimer.current?.id !== node.id) {
      clearHover()
      hoverTimer.current = { id: node.id, timer: window.setTimeout(() => update((s) => s.add(node.id)), EXPAND_DELAY) }
    }
  }

  const move = async (page: PageTreeNode, body: MovePageBody, message?: string) => {
    endDrag()
    try {
      await api.movePage(page.id, body)
      if (body.parentId) update((s) => s.add(body.parentId!))
      refresh()
      if (message) toast(message)
    } catch (err) {
      toastError(err)
    }
  }

  const onRowDrop = (e: DragEvent, target: PageTreeNode) => {
    e.preventDefault()
    if (!dragging || !drop || drop === 'root' || !canDropOn(target.id)) return endDrag()
    const from = locate(tree, dragging.id)

    if (drop.pos === 'inside') {
      if (from?.parentId === target.id) return endDrag()
      void move(dragging, { setParent: true, parentId: target.id }, `Moved under “${target.title}”`)
      return
    }

    const to = locate(tree, target.id)
    if (!to) return endDrag()
    const ids = to.siblings.map((n) => n.id).filter((id) => id !== dragging.id)
    ids.splice(ids.indexOf(target.id) + (drop.pos === 'after' ? 1 : 0), 0, dragging.id)
    const unchanged = from?.parentId === to.parentId && to.siblings.every((n, i) => n.id === ids[i])
    if (unchanged) return endDrag()
    void move(
      dragging,
      { setParent: true, parentId: to.parentId, orderedSiblingIds: ids, switchToManual: true },
      space.sortMode === 'alpha' ? 'Order saved. This space now uses manual sorting.' : undefined,
    )
  }

  const renderNodes = (nodes: PageTreeNode[], depth: number) => (
    <ul>
      {nodes.map((node) => {
        const open = expanded.has(node.id)
        const hasChildren = node.children.length > 0
        const target = drop && drop !== 'root' && drop.id === node.id ? drop.pos : null
        return (
          <li key={node.id}>
            <div
              draggable={!!user}
              onDragStart={(e) => {
                e.dataTransfer.effectAllowed = 'copyMove'
                // Dropping a page into the editor inserts a link that survives renames.
                e.dataTransfer.setData('text/html', `<a href="${permalink(node.id)}">${escapeHtml(node.title)}</a>`)
                e.dataTransfer.setData('text/plain', node.title)
                // Chrome cancels the drag if the DOM changes synchronously here.
                setTimeout(() => setDragging(node))
              }}
              onDragEnd={endDrag}
              onDragOver={(e) => onRowDragOver(e, node)}
              onDragLeave={(e) => {
                if (e.currentTarget.contains(e.relatedTarget as Node | null)) return
                clearHover()
                setDrop(null)
              }}
              onDrop={(e) => onRowDrop(e, node)}
              className={cx('group relative flex items-center rounded-md', dragging?.id === node.id && 'opacity-40')}
            >
              <NavLink
                to={pageHref(space.slug, node.slug)}
                draggable={false}
                style={{ paddingLeft: 26 + depth * 14 }}
                className={({ isActive }) =>
                  cx(
                    'flex h-[30px] min-w-0 flex-1 items-center gap-1.5 rounded-md pr-1.5',
                    user && 'group-hover:pr-8 group-focus-within:pr-8',
                    target === 'inside'
                      ? 'bg-accent-soft outline-2 -outline-offset-2 outline-accent'
                      : isActive
                        ? 'bg-accent-soft font-medium text-accent'
                        : 'text-ink/85 hover:bg-sunken',
                  )
                }
              >
                <span className="min-w-0 truncate">{node.title}</span>
                <VisibilityGlyph value={node.visibility} size={11} />
              </NavLink>
              <span className="absolute top-0 flex h-full items-center" style={{ left: 4 + depth * 14 }}>
                {hasChildren ? (
                  <button
                    type="button"
                    aria-expanded={open}
                    aria-label={`${open ? 'Collapse' : 'Expand'} ${node.title}`}
                    onClick={() => update((s) => (open ? s.delete(node.id) : s.add(node.id)))}
                    className="grid size-5 place-items-center rounded text-faint hover:bg-line hover:text-ink"
                  >
                    <ChevronRight size={14} className={cx('transition-transform', open && 'rotate-90')} />
                  </button>
                ) : (
                  <span aria-hidden className="grid size-5 place-items-center text-line-strong">
                    <FileText size={12} />
                  </span>
                )}
              </span>
              {user && (
                <button
                  type="button"
                  aria-label={`Add a page under ${node.title}`}
                  title="Add subpage"
                  onClick={() => openDialog({ type: 'new-page', spaceId: space.id, parentId: node.id })}
                  className="absolute right-1 grid size-6 place-items-center rounded text-muted opacity-0 group-hover:opacity-100 hover:bg-line hover:text-ink focus-visible:opacity-100"
                >
                  <Plus size={14} />
                </button>
              )}
              {(target === 'before' || target === 'after') && (
                <span
                  aria-hidden
                  className={cx(
                    'pointer-events-none absolute right-1 h-0.5 rounded-full bg-accent',
                    target === 'before' ? '-top-px' : '-bottom-px',
                  )}
                  style={{ left: 8 + depth * 14 }}
                />
              )}
            </div>
            {open && hasChildren && renderNodes(node.children, depth + 1)}
          </li>
        )
      })}
    </ul>
  )

  if (tree.length === 0) {
    return <p className="px-2 py-1 text-[13px] text-muted">{user ? 'No pages in this space yet.' : 'No public pages here.'}</p>
  }

  return (
    <nav aria-label={`Pages in ${space.name}`}>
      {renderNodes(tree, 0)}
      {dragging && (
        <div
          onDragOver={(e) => {
            e.preventDefault()
            e.dataTransfer.dropEffect = 'move'
            setDrop('root')
          }}
          onDragLeave={() => setDrop(null)}
          onDrop={(e) => {
            e.preventDefault()
            if (locate(tree, dragging.id)?.parentId === null) return endDrag()
            void move(dragging, { setParent: true, parentId: null }, 'Moved to the top level')
          }}
          className={cx(
            'mt-2 flex h-10 items-center justify-center gap-2 rounded-md border border-dashed text-[13px]',
            drop === 'root' ? 'border-accent bg-accent-soft text-accent' : 'border-line-strong text-muted',
          )}
        >
          <CornerLeftUp size={14} /> Move to top level
        </div>
      )}
    </nav>
  )
}
