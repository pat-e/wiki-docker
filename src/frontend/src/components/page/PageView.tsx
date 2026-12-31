import { useEffect, useState } from 'react'
import { useBlocker, useLocation, useNavigate } from 'react-router-dom'
import { PageViewer } from '@/editor/PageViewer'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { usePageColumn } from '@/lib/pageWidth'
import type { Page } from '@/lib/types'
import { unsaved } from '@/lib/unsaved'
import { fullDate, isTypingTarget, pageHref, relativeTime } from '@/lib/utils'
import { VisibilityBadge } from '../ui/Bits'
import { useFeedback } from '../ui/Feedback'
import { AccessModal } from './AccessModal'
import { AttachmentsSection } from './AttachmentsSection'
import { HistoryModal } from './HistoryModal'
import { PageActions } from './PageActions'
import { PageEditor } from './PageEditor'

interface Props {
  page: Page
  onChange: (next: Page | ((p: Page) => Page)) => void
}

export function PageView({ page, onChange }: Props) {
  const { settings } = useApp()
  const { refresh, setOpenPage } = useWiki()
  const { confirm, toast } = useFeedback()
  const navigate = useNavigate()
  const location = useLocation()
  const column = usePageColumn()
  const startInEdit = (location.state as { edit?: boolean } | null)?.edit === true
  const [editing, setEditing] = useState(startInEdit && page.canEdit)
  const [accessOpen, setAccessOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)

  useEffect(() => {
    document.title = `${editing ? 'Editing ' : ''}${page.title} · ${settings.siteTitle}`
  }, [page.title, editing, settings.siteTitle])

  useEffect(() => {
    setOpenPage({ id: page.id, spaceId: page.spaceId, title: page.title, canEdit: page.canEdit, editing })
    return () => setOpenPage(null)
  }, [page.id, page.spaceId, page.title, page.canEdit, editing, setOpenPage])

  // One-time flag from "New page"; drop it so that reloading shows the page instead of the editor.
  useEffect(() => {
    if (startInEdit) navigate(location.pathname, { replace: true, state: null })
  }, [startInEdit, navigate, location.pathname])

  useEffect(() => {
    if (editing || !page.canEdit) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'e' || e.ctrlKey || e.metaKey || e.altKey || isTypingTarget(e.target)) return
      e.preventDefault()
      setEditing(true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [editing, page.canEdit])

  const confirmDiscard = () =>
    confirm({
      title: 'Discard unsaved changes?',
      body: `Your edits to “${page.title}” haven’t been saved.`,
      confirmLabel: 'Discard changes',
      cancelLabel: 'Keep editing',
      danger: true,
    })

  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      unsaved.get() &&
      currentLocation.pathname !== nextLocation.pathname &&
      // Someone else renamed the page that is being edited: same page, new address.
      !(nextLocation.state as { renamed?: boolean } | null)?.renamed,
  )
  useEffect(() => {
    if (blocker.state !== 'blocked') return
    void confirmDiscard().then((ok) => {
      if (!ok) return blocker.reset()
      unsaved.set(false)
      blocker.proceed()
    })
    // The prompt must open once per blocked navigation, not on every render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [blocker.state])

  const applySaved = (next: Page) => {
    unsaved.set(false)
    onChange(next)
    if (next.slug !== page.slug || next.spaceSlug !== page.spaceSlug) {
      navigate(pageHref(next.spaceSlug, next.slug), { replace: true })
    }
    refresh()
  }

  const dialogs = (
    <>
      {accessOpen && (
        <AccessModal
          page={page}
          onClose={() => setAccessOpen(false)}
          onSaved={(p) => {
            onChange((prev) => ({
              ...prev,
              visibility: p.visibility,
              permissions: p.permissions,
              canManagePermissions: p.canManagePermissions,
            }))
            refresh()
          }}
        />
      )}
      {historyOpen && (
        <HistoryModal
          page={page}
          onClose={() => setHistoryOpen(false)}
          onRestored={(p, version) => {
            setHistoryOpen(false)
            applySaved(p)
            toast(`Restored version ${version}`)
          }}
        />
      )}
    </>
  )

  if (editing) {
    return (
      <>
        <PageEditor
          page={page}
          onChange={onChange}
          onOpenAccess={() => setAccessOpen(true)}
          onSaved={(p) => {
            applySaved(p)
            setEditing(false)
          }}
          onCancel={async () => {
            if (unsaved.get() && !(await confirmDiscard())) return
            unsaved.set(false)
            setEditing(false)
          }}
        />
        {dialogs}
      </>
    )
  }

  return (
    <article className={column}>
      <header className="mb-7">
        <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
          <h1 className="min-w-0 flex-1 basis-72 text-[2rem] leading-tight font-semibold tracking-[-0.02em] text-balance [overflow-wrap:anywhere]">
            {page.title}
          </h1>
          <PageActions
            page={page}
            onChange={onChange}
            onEdit={() => setEditing(true)}
            onOpenAccess={() => setAccessOpen(true)}
            onOpenHistory={() => setHistoryOpen(true)}
          />
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[13px] text-muted">
          <VisibilityBadge
            value={page.visibility}
            onClick={page.canManagePermissions ? () => setAccessOpen(true) : undefined}
          />
          <span title={fullDate(page.updatedAt)}>
            Updated {relativeTime(page.updatedAt)}
            {page.updatedByName && ` by ${page.updatedByName}`}
          </span>
        </div>
      </header>
      <PageViewer key={page.version} pageId={page.id} content={page.contentJson} attachments={page.attachments} />
      {!!page.attachments?.length && <AttachmentsSection page={page} onChange={onChange} />}
      {dialogs}
    </article>
  )
}
