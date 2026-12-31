import { useEffect, useId, useState } from 'react'
import { api } from '@/lib/api'
import type { PageTreeNode, Space } from '@/lib/types'
import { flattenTree } from '@/lib/utils'

/** Space and parent page pickers. `excludeId` hides a page and everything below it. */
export function ParentSelect({
  spaces,
  spaceId,
  parentId,
  excludeId,
  showParent,
  onChange,
}: {
  spaces: Space[]
  spaceId: string
  parentId: string | null
  excludeId?: string
  /** Also spells out the chosen parent, which is easy to miss in a closed list. */
  showParent?: boolean
  onChange: (spaceId: string, parentId: string | null) => void
}) {
  const id = useId()
  const [loaded, setLoaded] = useState<{ spaceId: string; tree: PageTreeNode[] } | null>(null)

  useEffect(() => {
    if (!spaceId) return
    const ctrl = new AbortController()
    api.spaceTree(spaceId, ctrl.signal).then(
      (r) => setLoaded({ spaceId, tree: r.tree }),
      () => !ctrl.signal.aborted && setLoaded({ spaceId, tree: [] }),
    )
    return () => ctrl.abort()
  }, [spaceId])

  const prune = (nodes: PageTreeNode[]): PageTreeNode[] =>
    nodes.filter((n) => n.id !== excludeId).map((n) => ({ ...n, children: prune(n.children) }))
  const ready = loaded?.spaceId === spaceId
  const options = ready ? flattenTree(prune(loaded.tree)) : []
  const parent = options.find((o) => o.node.id === parentId)?.node

  return (
    <div className="grid gap-4 sm:grid-cols-2">
      <div>
        <label htmlFor={`${id}-space`} className="mb-1 block text-[13px] font-medium">
          Space
        </label>
        <select id={`${id}-space`} className="field" value={spaceId} onChange={(e) => onChange(e.target.value, null)}>
          {spaces.map((s) => (
            <option key={s.id} value={s.id}>
              {s.icon} {s.name}
            </option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor={`${id}-parent`} className="mb-1 block text-[13px] font-medium">
          Under page
        </label>
        <select
          id={`${id}-parent`}
          className="field"
          disabled={!ready}
          value={ready ? (parentId ?? '') : ''}
          onChange={(e) => onChange(spaceId, e.target.value || null)}
        >
          <option value="">None (top level)</option>
          {options.map(({ node, depth }) => (
            <option key={node.id} value={node.id}>
              {'\u00a0\u00a0\u00a0'.repeat(depth)}
              {node.title}
            </option>
          ))}
        </select>
      </div>
      {showParent && parent && (
        <p role="status" className="-mt-2 text-[13px] text-muted [overflow-wrap:anywhere] sm:col-span-2">
          Parent: <strong className="font-semibold text-ink">{parent.title}</strong>
        </p>
      )}
    </div>
  )
}
