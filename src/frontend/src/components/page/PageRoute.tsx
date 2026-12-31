import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, ApiError } from '@/lib/api'
import { forgetGuestVisit, recordGuestVisit } from '@/lib/guestRecents'
import { usePageColumn } from '@/lib/pageWidth'
import type { Page } from '@/lib/types'
import { cx, pageHref } from '@/lib/utils'
import { Skeleton } from '../ui/Bits'
import { PageProblem } from './PageProblem'
import { PageView } from './PageView'

function PageSkeleton() {
  const column = usePageColumn()
  return (
    <div role="status" aria-label="Loading page" className={cx('space-y-4', column)}>
      <Skeleton className="h-9 w-2/3" />
      <Skeleton className="h-4 w-1/3" />
      <Skeleton className="mt-8 h-4 w-full" />
      <Skeleton className="h-4 w-11/12" />
      <Skeleton className="h-4 w-4/5" />
    </div>
  )
}

export function PageRoute() {
  const { spaceSlug = '', pageSlug = '' } = useParams()
  const { user } = useApp()
  const { revision, setCrumbs } = useWiki()
  const [page, setPage] = useState<Page | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [attempt, setAttempt] = useState(0)

  const current = useRef(page)
  current.current = page
  const isCurrent = page?.spaceSlug === spaceSlug && page.slug === pageSlug
  // After a rename the page stays on screen until the URL has caught up. It may be open in the editor.
  const address = useRef<{ id: string; spaceSlug: string; pageSlug: string } | null>(null)
  if (isCurrent) address.current = { id: page.id, spaceSlug, pageSlug }
  const known = address.current
  const matches = !!page && known?.id === page.id && known.spaceSlug === spaceSlug && known.pageSlug === pageSlug
  const onScreen = useRef(matches)
  onScreen.current = matches

  useEffect(() => {
    // After a rename the URL changes to match the page already on screen.
    const shown = current.current
    if (shown?.spaceSlug === spaceSlug && shown.slug === pageSlug) return
    const ctrl = new AbortController()
    setError(null)
    api.pageBySlug(spaceSlug, pageSlug, ctrl.signal).then(
      (p) => {
        setPage(p)
        if (!user) recordGuestVisit(p)
      },
      (err) => !ctrl.signal.aborted && setError(err),
    )
    return () => ctrl.abort()
  }, [spaceSlug, pageSlug, attempt, user])

  // Moves and renames elsewhere change breadcrumbs, access and possibly this page's own address.
  const navigate = useNavigate()
  const lastRevision = useRef(revision)
  useEffect(() => {
    if (lastRevision.current === revision) return
    lastRevision.current = revision
    const id = current.current?.id
    if (!id) return
    let stale = false
    api.page(id).then(
      (p) => {
        if (stale || current.current?.id !== p.id) return
        const moved = p.slug !== current.current.slug || p.spaceSlug !== current.current.spaceSlug
        setPage(p)
        if (moved) navigate(pageHref(p.spaceSlug, p.slug), { replace: true, state: { renamed: true } })
      },
      (err) => {
        // Deleting a page leads to its parent; the deleted page being gone is no problem of that one.
        const shown = onScreen.current && current.current?.id === id
        if (!stale && shown && err instanceof ApiError && err.status === 404) setError(err)
      },
    )
    return () => {
      stale = true
    }
  }, [revision, navigate])

  useEffect(() => {
    if (matches) setCrumbs(page.breadcrumbs)
  }, [matches, page, setCrumbs])
  useEffect(() => () => setCrumbs([]), [setCrumbs])

  // Merges by id, so a slow response for a page that was left behind can't replace the current one.
  const update = useCallback((next: Page | ((p: Page) => Page)) => {
    setPage((prev) => {
      if (!prev) return prev
      const value = typeof next === 'function' ? next(prev) : next
      return value.id === prev.id ? value : prev
    })
  }, [])

  if (error) {
    return (
      <PageProblem
        error={error}
        onRetry={() => {
          setPage(null)
          setAttempt((a) => a + 1)
        }}
      />
    )
  }
  if (!page || !matches) return <PageSkeleton />
  return <PageView key={page.id} page={page} onChange={update} />
}

export function PermalinkRoute() {
  const { pageId = '' } = useParams()
  const navigate = useNavigate()
  const [error, setError] = useState<unknown>(null)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const ctrl = new AbortController()
    setError(null)
    api.page(pageId, ctrl.signal).then(
      (p) => navigate(pageHref(p.spaceSlug, p.slug), { replace: true }),
      (err) => {
        if (ctrl.signal.aborted) return
        // A malformed id is rejected by the database rather than reported as missing.
        const malformed = !/^[0-9a-f-]{36}$/i.test(pageId)
        setError(malformed ? new ApiError(404, 'page not found') : err)
        forgetGuestVisit(pageId)
      },
    )
    return () => ctrl.abort()
  }, [pageId, navigate, attempt])

  return error ? <PageProblem error={error} onRetry={() => setAttempt((a) => a + 1)} /> : <PageSkeleton />
}
