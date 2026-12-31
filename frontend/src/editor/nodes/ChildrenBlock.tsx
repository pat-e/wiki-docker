import { InputRule, mergeAttributes, Node } from '@tiptap/core'
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react'
import { ListTree, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Skeleton, VisibilityGlyph } from '@/components/ui/Bits'
import { IconButton } from '@/components/ui/Button'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import type { PageTreeNode } from '@/lib/types'
import { cx } from '@/lib/utils'
import { usePageId } from '../PageIdContext'

function ChildrenBlockView({ node, editor, updateAttributes, deleteNode }: NodeViewProps) {
  const pageId = usePageId()
  const { user } = useApp()
  const { revision, openDialog, currentSpace } = useWiki()
  const depth = Number(node.attrs.depth) || 0
  const [children, setChildren] = useState<PageTreeNode[] | null>(null)
  const [error, setError] = useState('')
  const editing = editor.isEditable

  // `revision` changes whenever pages are created, moved, renamed or deleted, which keeps the list live.
  useEffect(() => {
    if (!pageId) return
    const ctrl = new AbortController()
    api.pageChildren(pageId, depth, ctrl.signal).then(
      (list) => {
        setChildren(list)
        setError('')
      },
      (err) => !ctrl.signal.aborted && setError(errorMessage(err)),
    )
    return () => ctrl.abort()
  }, [pageId, depth, revision])

  return (
    <NodeViewWrapper className="children-block rounded-lg" contentEditable={false} data-drag-handle={editing || undefined}>
      {editing && (
        <div className="flex h-9 items-center gap-2 rounded-t-lg border bg-sidebar pr-1 pl-3 text-[13px] text-muted">
          <ListTree size={14} />
          <span className="flex-1">Subpages, updated automatically</span>
          <div role="group" aria-label="Depth" className="flex rounded-md bg-sunken p-0.5">
            {[
              { value: 1, label: 'Direct' },
              { value: 0, label: 'All levels' },
            ].map((o) => (
              <button
                key={o.value}
                type="button"
                aria-pressed={(depth === 0) === (o.value === 0)}
                onClick={() => updateAttributes({ depth: o.value })}
                className={cx(
                  'h-5 rounded px-1.5 text-xs',
                  (depth === 0) === (o.value === 0)
                    ? 'bg-canvas font-medium text-ink shadow-xs dark:bg-line-strong'
                    : 'hover:text-ink',
                )}
              >
                {o.label}
              </button>
            ))}
          </div>
          <IconButton label="Remove subpages list" size="sm" onClick={deleteNode}>
            <Trash2 size={13} />
          </IconButton>
        </div>
      )}
      <div className={cx(editing && 'rounded-b-lg border border-t-0 px-3 py-2')}>
        {error ? (
          <p className="text-sm text-danger">{error}</p>
        ) : !children ? (
          <div className="space-y-2 py-1">
            <Skeleton className="h-4 w-48" />
            <Skeleton className="h-4 w-36" />
          </div>
        ) : children.length === 0 ? (
          <p className="flex flex-wrap items-center gap-x-3 text-[0.9375rem] text-muted">
            No subpages yet.
            {user && !editing && pageId && currentSpace && (
              <button
                type="button"
                onClick={() => openDialog({ type: 'new-page', spaceId: currentSpace.id, parentId: pageId })}
                className="inline-flex items-center gap-1 text-accent hover:underline"
              >
                <Plus size={14} /> Add a subpage
              </button>
            )}
          </p>
        ) : (
          <ChildList nodes={children} disabled={editing} />
        )}
      </div>
    </NodeViewWrapper>
  )
}

function ChildList({ nodes, disabled, nested }: { nodes: PageTreeNode[]; disabled: boolean; nested?: boolean }) {
  const { hrefFor } = useWiki()
  return (
    <div role="list" className={cx('text-[0.9375rem]', nested && 'ml-2 border-l pl-4')}>
      {nodes.map((n) => (
        <div role="listitem" key={n.id} className="py-0.5">
          <span className="inline-flex max-w-full items-center gap-1.5">
            <Link
              to={hrefFor(n)}
              draggable={false}
              tabIndex={disabled ? -1 : undefined}
              onClick={(e) => disabled && e.preventDefault()}
            >
              {n.title}
            </Link>
            <VisibilityGlyph value={n.visibility} />
          </span>
          {n.children.length > 0 && <ChildList nodes={n.children} disabled={disabled} nested />}
        </div>
      ))}
    </div>
  )
}

export const ChildrenBlock = Node.create({
  name: 'childrenBlock',
  group: 'block',
  atom: true,
  draggable: true,

  addAttributes() {
    return {
      /** 1 = direct children, 0 = every nested level. */
      depth: {
        default: 1,
        parseHTML: (el) => {
          const n = Number.parseInt(el.getAttribute('data-depth') ?? '1', 10)
          return Number.isFinite(n) && n >= 0 ? n : 1
        },
        renderHTML: (attrs) => ({ 'data-depth': String(attrs.depth) }),
      },
    }
  },

  parseHTML() {
    return [{ tag: 'div[data-type="children-block"]' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { 'data-type': 'children-block' })]
  },

  renderText: () => '',

  addNodeView() {
    return ReactNodeViewRenderer(ChildrenBlockView)
  },

  /** Typing the complete macro, `{children}`, works without touching the menu. */
  addInputRules() {
    return [
      new InputRule({
        find: /(?:^|\s)\{(children|subpages)\}$/,
        handler: ({ range, chain }) => {
          chain().deleteRange(range).insertContent({ type: this.name }).run()
        },
      }),
    ]
  },
})
