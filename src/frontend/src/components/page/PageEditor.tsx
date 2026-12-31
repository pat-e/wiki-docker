import { EditorContent, useEditor } from '@tiptap/react'
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api } from '@/lib/api'
import { usePageColumn, usePageWidth } from '@/lib/pageWidth'
import type { Attachment, Page } from '@/lib/types'
import { unsaved } from '@/lib/unsaved'
import { cx, modKey } from '@/lib/utils'
import { CollabProvider, contentDoc, type SoloReason } from '@/editor/collabProvider'
import { cleanPastedHTML, documentSchema, editorExtensions } from '@/editor/extensions'
import { PageIdProvider } from '@/editor/PageIdContext'
import { PageViewer } from '@/editor/PageViewer'
import { SlashStore } from '@/editor/slash'
import { SlashMenu } from '@/editor/SlashMenu'
import { Toolbar } from '@/editor/Toolbar'
import { insertAttachments } from '@/editor/uploads'
import { useContentLinks } from '@/editor/useContentLinks'
import { VisibilityBadge } from '../ui/Bits'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { AttachmentsSection } from './AttachmentsSection'
import { PresenceBar } from './PresenceBar'

interface Props {
  page: Page
  onChange: (next: (p: Page) => Page) => void
  onSaved: (page: Page) => void
  onCancel: () => void
  onOpenAccess: () => void
}

const SESSION_ENDED: Record<Exclude<SoloReason, 'unavailable'>, string> = {
  reset: 'This page was restored to another version or deleted. Your unsaved text is still here, but no longer shared.',
  outdated: 'This page changed while you were disconnected. Your unsaved text is still here, but no longer shared.',
  revoked: 'Live editing ended because you were signed out or can no longer edit this page.',
}

/** The bar above the text follows the page width, a little wider than the text in the centred layout. */
function useBarColumn(): string {
  return usePageWidth() === 'compact' ? 'mx-auto max-w-[64rem] px-3 sm:px-5' : 'px-4 sm:px-8'
}

/** Joins the live session of the page, then opens the editor on the shared document. */
export function PageEditor(props: Props) {
  const { page, onCancel } = props
  const { user } = useApp()
  const { refresh } = useWiki()
  const [collab, setCollab] = useState<CollabProvider | null>(null)
  const [attempt, setAttempt] = useState(0)
  const column = usePageColumn()
  const bar = useBarColumn()
  const start = useRef({ page, name: '' })
  start.current = { page, name: user?.displayName || user?.username || '' }

  useEffect(() => {
    const provider = new CollabProvider(start.current.page, documentSchema, start.current.name)
    let stale = false
    void provider.ready.then(() => !stale && setCollab(provider))
    return () => {
      stale = true
      setCollab(null)
      provider.destroy()
    }
  }, [attempt])

  if (collab) {
    return (
      <LiveEditor
        key={collab.ydoc.clientID}
        {...props}
        collab={collab}
        onRestart={() => {
          refresh()
          setAttempt((a) => a + 1)
        }}
      />
    )
  }
  return (
    <article>
      <div className="sticky top-0 z-20 border-b bg-canvas">
        <div className={cx('flex h-20 items-start justify-between py-2', bar)}>
          <span role="status" className="py-1.5 text-[13px] text-muted">
            Opening editor…
          </span>
          <Button onClick={onCancel}>Cancel</Button>
        </div>
      </div>
      <div className={column}>
        <h1 className="mb-6 text-[2rem] leading-tight font-semibold tracking-[-0.02em] [overflow-wrap:anywhere]">{page.title}</h1>
        <PageViewer pageId={page.id} content={page.contentJson} attachments={page.attachments} />
      </div>
    </article>
  )
}

interface LiveProps extends Props {
  collab: CollabProvider
  /** Drops the local document and joins again with the current page. */
  onRestart: () => void
}

function LiveEditor({ page, onChange, onSaved, onCancel, onOpenAccess, collab, onRestart }: LiveProps) {
  const { confirm, toast, toastError } = useFeedback()
  const { refresh } = useWiki()
  const { status, soloReason, self, peers, title, saved: savedByPeer } = useSyncExternalStore(collab.subscribe, collab.getState)
  const [note, setNote] = useState('')
  const [contentDirty, setContentDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [store] = useState(() => new SlashStore())
  const titleRef = useRef<HTMLTextAreaElement>(null)
  const onLinkClick = useContentLinks(true)
  const column = usePageColumn()
  const bar = useBarColumn()

  const addAttachment = useCallback(
    (a: Attachment) => onChange((p) => ({ ...p, attachments: [a, ...(p.attachments ?? [])] })),
    [onChange],
  )
  const handlers = useRef({ addAttachment, toastError })
  handlers.current = { addAttachment, toastError }

  const [extensions] = useState(() =>
    editorExtensions(
      {
        pageId: page.id,
        onUploaded: (a) => handlers.current.addAttachment(a),
        onError: (err) => handlers.current.toastError(err),
      },
      store,
      { ydoc: collab.ydoc, awareness: collab.awareness, user: collab.user },
    ),
  )

  const editor = useEditor({
    immediatelyRender: true,
    extensions,
    shouldRerenderOnTransaction: false,
    editorProps: {
      attributes: { 'aria-label': 'Page content' },
      transformPastedHTML: cleanPastedHTML,
    },
  })

  // The document is shared, so "unsaved" means that it differs from the stored page, whoever made the edits.
  const storedDoc = useMemo(() => contentDoc(editor.schema, page.contentJson), [editor, page.contentJson])
  useEffect(() => {
    const compare = () => setContentDirty(!storedDoc.eq(editor.state.doc))
    compare()
    editor.on('update', compare)
    return () => void editor.off('update', compare)
  }, [editor, storedDoc])

  const dirty = contentDirty || title.trim() !== page.title.trim()
  const alone = status !== 'live' || peers.length < 2
  useEffect(() => {
    // Leaving loses nothing as long as someone else keeps the shared document open.
    unsaved.set(dirty && alone)
  }, [dirty, alone])
  useEffect(() => () => unsaved.set(false), [])

  // `page` follows what is stored: refetch it when others save, and when it was old to begin with.
  useEffect(() => {
    if (savedByPeer || collab.version !== page.version) refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [savedByPeer, collab, refresh])
  const storedTitle = useRef(page.title)
  useEffect(() => {
    collab.followTitle(storedTitle.current, page.title)
    storedTitle.current = page.title
  }, [collab, page.title])

  const ended = useRef({ dirty, onRestart })
  ended.current = { dirty, onRestart }
  useEffect(() => {
    if (!soloReason || soloReason === 'unavailable') return
    if (soloReason === 'revoked' || ended.current.dirty) return toastError(new Error(SESSION_ENDED[soloReason]))
    ended.current.onRestart()
  }, [soloReason, toastError])

  const leave = () => {
    if (dirty && !alone) toast('Your edits stay in the shared draft while others are editing')
    onCancel()
  }

  // New pages open with the cursor in the text; it is what people came to write.
  useEffect(() => {
    editor.commands.focus('start', { scrollIntoView: false })
  }, [editor])

  // Grow the title with its text.
  useEffect(() => {
    const el = titleRef.current
    if (!el) return
    const fit = () => {
      el.style.height = 'auto'
      el.style.height = `${el.scrollHeight}px`
    }
    fit()
    // The width changes with the window, the sidebar and the page width preference.
    let width = el.clientWidth
    let frame = 0
    const observer = new ResizeObserver(() => {
      if (el.clientWidth === width) return
      width = el.clientWidth
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(fit)
    })
    observer.observe(el)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
    }
  }, [title])

  const save = async () => {
    if (saving) return
    if (!title.trim()) {
      toastError(new Error('Give the page a title before saving'))
      titleRef.current?.focus()
      return
    }
    if (!dirty) {
      leave()
      return
    }
    setSaving(true)
    try {
      const latest = await api.page(page.id)
      if (latest.version !== collab.version) await collab.waitForVersion(latest.version)
      if (latest.version !== collab.version) {
        const overwrite = await confirm({
          title: 'This page changed while you were editing',
          body: `${latest.updatedByName || 'Someone'} saved version ${latest.version} in the meantime. Saving now replaces it with your version. Theirs stays available in the version history.`,
          confirmLabel: 'Save my version',
          cancelLabel: 'Keep editing',
        })
        if (!overwrite) return setSaving(false)
      }
      const saved = await api.updatePage(page.id, {
        title: title.trim(),
        changeNote: note.trim(),
        ...(contentDirty && {
          contentJson: editor.getJSON(),
          contentHtml: editor.getHTML(),
          contentText: editor.getText({ blockSeparator: '\n' }).replace(/\n{2,}/g, '\n').trim(),
        }),
      })
      collab.markSaved(saved)
      toast('Page saved')
      onSaved(saved)
    } catch (err) {
      toastError(err)
      setSaving(false)
    }
  }

  const actions = useRef({ save, leave })
  actions.current = { save, leave }
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 's') {
        e.preventDefault()
        if (!document.querySelector('dialog[open]')) void actions.current.save()
      } else if (e.key === 'Escape' && !e.isComposing && !document.querySelector('dialog[open]')) {
        // Menus and inline inputs stop propagation when they use Escape themselves. defaultPrevented is no
        // guide here: ProseMirror sets it on every Escape.
        // Otherwise the same key press would also dismiss the prompt that leaving opens.
        e.preventDefault()
        actions.current.leave()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <article>
      <div className="sticky top-0 z-20 border-b bg-canvas">
        <div className={cx('py-2', bar)}>
          <div className="mb-1.5 flex flex-wrap items-center gap-2">
            <VisibilityBadge value={page.visibility} onClick={page.canManagePermissions ? onOpenAccess : undefined} />
            <span role="status" className="text-[13px] text-muted">
              {dirty ? 'Unsaved changes' : savedByPeer ? `Saved by ${savedByPeer.updatedBy}` : 'No changes yet'}
            </span>
            <PresenceBar status={status} self={self} peers={peers} />
            <input
              className="field h-8 w-auto! min-w-0 flex-1 max-sm:order-last max-sm:basis-full sm:ml-auto sm:max-w-64"
              aria-label="What changed (optional)"
              placeholder="What changed? (optional)"
              value={note}
              maxLength={200}
              onChange={(e) => setNote(e.target.value)}
            />
            <Button onClick={leave} className="max-sm:ml-auto" title="Leave the editor (Esc)">
              Cancel
            </Button>
            <Button variant="primary" loading={saving} onClick={() => void save()} title={`Save (${modKey}+S)`}>
              Save
            </Button>
          </div>
          <Toolbar editor={editor} />
        </div>
      </div>

      <div className={column}>
        <textarea
          ref={titleRef}
          rows={1}
          aria-label="Page title"
          placeholder="Page title"
          value={title}
          onChange={(e) => collab.setTitle(e.target.value.replace(/\n/g, ' '))}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault()
              editor.commands.focus('start')
            }
          }}
          className="mb-6 block w-full resize-none overflow-hidden bg-transparent text-[2rem] leading-tight font-semibold tracking-[-0.02em] outline-none placeholder:text-faint"
        />
        <PageIdProvider value={page.id}>
          <EditorContent editor={editor} className="wiki-content is-editing" onClick={onLinkClick} />
        </PageIdProvider>
        <SlashMenu store={store} />
        <AttachmentsSection page={page} onChange={onChange} onInsert={(a) => insertAttachments(editor, [a])} />
      </div>
    </article>
  )
}
