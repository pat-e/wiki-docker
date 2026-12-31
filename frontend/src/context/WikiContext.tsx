import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { useMatch } from 'react-router-dom'
import { useFeedback } from '@/components/ui/Feedback'
import { api, ApiError } from '@/lib/api'
import type { Breadcrumb, Page, PageTreeNode, Space } from '@/lib/types'
import { pageHref, permalink, readStorage, writeStorage } from '@/lib/utils'

export type WikiDialog =
  | { type: 'search' }
  | { type: 'account' }
  | { type: 'admin' }
  | { type: 'space'; space?: Space }
  | { type: 'new-page'; spaceId?: string; parentId?: string | null }
  | { type: 'move'; page: Page }

/** The page being read or edited, for actions outside its view. */
export interface OpenPage {
  id: string
  spaceId: string
  title: string
  canEdit: boolean
  editing: boolean
}

interface WikiState {
  spaces: Space[] | null
  /** The space shown in the sidebar: from the URL, else the one used last. */
  currentSpace: Space | null
  tree: PageTreeNode[] | null
  /** Increments after every structural change, so live views (subpage lists) know to refetch. */
  revision: number
  refresh: () => void
  hrefFor: (node: { id: string; spaceId: string; slug: string }) => string
  crumbs: Breadcrumb[]
  setCrumbs: (crumbs: Breadcrumb[]) => void
  openPage: OpenPage | null
  setOpenPage: (page: OpenPage | null) => void
  dialog: WikiDialog | null
  openDialog: (dialog: WikiDialog) => void
  closeDialog: () => void
}

const WikiContext = createContext<WikiState | null>(null)

export function useWiki(): WikiState {
  const ctx = useContext(WikiContext)
  if (!ctx) throw new Error('useWiki must be used inside WikiProvider')
  return ctx
}

const LAST_SPACE = 'wiki-last-space'

export function WikiProvider({ children }: { children: ReactNode }) {
  const { toastError } = useFeedback()
  const routeSlug = useMatch('/s/:spaceSlug/*')?.params.spaceSlug
  const [spaces, setSpaces] = useState<Space[] | null>(null)
  const [lastSlug, setLastSlug] = useState(() => readStorage<string | null>(LAST_SPACE, null))
  const [treeState, setTreeState] = useState<{ spaceId: string; tree: PageTreeNode[] } | null>(null)
  const [revision, setRevision] = useState(0)
  const [crumbs, setCrumbs] = useState<Breadcrumb[]>([])
  const [dialog, setDialog] = useState<WikiDialog | null>(null)
  const [openPage, setOpenPage] = useState<OpenPage | null>(null)

  const onError = useRef(toastError)
  onError.current = toastError

  const refresh = useCallback(() => setRevision((r) => r + 1), [])

  useEffect(() => {
    let stale = false
    api.spaces().then(
      (list) => !stale && setSpaces(list),
      (err) => {
        if (stale) return
        setSpaces((prev) => prev ?? [])
        if (!(err instanceof ApiError && err.status === 401)) onError.current(err)
      },
    )
    return () => {
      stale = true
    }
  }, [revision])

  const currentSpace = useMemo(() => {
    if (!spaces) return null
    return (
      spaces.find((s) => s.slug === routeSlug) ?? spaces.find((s) => s.slug === lastSlug) ?? spaces[0] ?? null
    )
  }, [spaces, routeSlug, lastSlug])

  useEffect(() => {
    if (!currentSpace || currentSpace.slug !== routeSlug) return
    setLastSlug(currentSpace.slug)
    writeStorage(LAST_SPACE, currentSpace.slug)
  }, [currentSpace, routeSlug])

  const spaceId = currentSpace?.id
  const sortMode = currentSpace?.sortMode
  useEffect(() => {
    if (!spaceId) return
    const ctrl = new AbortController()
    api.spaceTree(spaceId, ctrl.signal).then(
      (r) => setTreeState({ spaceId, tree: r.tree }),
      (err) => {
        if (ctrl.signal.aborted) return
        setTreeState((prev) => (prev?.spaceId === spaceId ? prev : { spaceId, tree: [] }))
        if (!(err instanceof ApiError && [401, 404].includes(err.status))) onError.current(err)
      },
    )
    return () => ctrl.abort()
  }, [spaceId, sortMode, revision])

  const value = useMemo<WikiState>(
    () => ({
      spaces,
      currentSpace,
      tree: treeState && treeState.spaceId === spaceId ? treeState.tree : null,
      revision,
      refresh,
      hrefFor: (node) => {
        const space = spaces?.find((s) => s.id === node.spaceId)
        return space ? pageHref(space.slug, node.slug) : permalink(node.id)
      },
      crumbs,
      setCrumbs,
      openPage,
      setOpenPage,
      dialog,
      openDialog: setDialog,
      closeDialog: () => setDialog(null),
    }),
    [spaces, currentSpace, treeState, spaceId, revision, refresh, crumbs, openPage, dialog],
  )
  return <WikiContext.Provider value={value}>{children}</WikiContext.Provider>
}
