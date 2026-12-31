import { Bookmark, Ellipsis, FileCode, FileDown, FolderInput, History, Link2, Pencil, Plus, Shield, Trash2 } from 'lucide-react'
import { useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, exportUrl } from '@/lib/api'
import type { Page } from '@/lib/types'
import { copyText, countNodes, findNode, pageHref, permalink, spaceHref } from '@/lib/utils'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Menu, MenuItem, MenuLink, MenuSeparator } from '../ui/Menu'

interface Props {
  page: Page
  onChange: (next: (p: Page) => Page) => void
  onEdit: () => void
  onOpenAccess: () => void
  onOpenHistory: () => void
}

export function PageActions({ page, onChange, onEdit, onOpenAccess, onOpenHistory }: Props) {
  const { user, settings } = useApp()
  const days = settings.trashRetentionDays
  const { tree, refresh, openDialog } = useWiki()
  const { confirm, toast, toastError } = useFeedback()
  const navigate = useNavigate()

  const remove = async () => {
    const node = tree && findNode(tree, page.id)
    const below = node ? countNodes(node.children) : 0
    const ok = await confirm({
      title: 'Move to recycle bin?',
      body: (
        <>
          <strong className="font-semibold text-ink">{page.title}</strong>
          {below > 0 && (
            <>
              {' '}
              and{' '}
              <strong className="font-semibold text-ink">{below === 1 ? 'its subpage' : `all ${below} pages below it`}</strong>
            </>
          )}{' '}
          will no longer be visible in the wiki. You can restore {below > 0 ? 'them' : 'it'} later from the Recycle bin
          {days > 0 && `, within ${days === 1 ? 'one day' : `${days} days`}`}.
        </>
      ),
      confirmLabel: below > 0 ? `Move ${below + 1} pages` : 'Move to recycle bin',
      danger: true,
    })
    if (!ok) return
    try {
      await api.deletePage(page.id)
      const parent = page.breadcrumbs.at(-2)
      navigate(parent ? pageHref(page.spaceSlug, parent.slug) : spaceHref(page.spaceSlug), { replace: true })
      refresh()
      toast(`Moved “${page.title}” to the recycle bin`, { label: 'View', onClick: () => navigate('/trash') })
    } catch (err) {
      toastError(err)
    }
  }

  const savingBookmark = useRef(false)
  const toggleBookmark = async () => {
    // One request at a time, so that a double click can't leave the server in the opposite state.
    if (savingBookmark.current) return
    savingBookmark.current = true
    const saved = !page.bookmarked
    onChange((p) => ({ ...p, bookmarked: saved }))
    try {
      await (saved ? api.bookmarkPage(page.id) : api.unbookmarkPage(page.id))
      toast(saved ? 'Saved for later' : 'Removed from Saved for later')
    } catch (err) {
      onChange((p) => ({ ...p, bookmarked: !saved }))
      toastError(err)
    } finally {
      savingBookmark.current = false
    }
  }

  const copyLink = async () => {
    if (await copyText(location.origin + permalink(page.id))) toast('Link copied')
    else toastError(new Error('Your browser blocked copying'))
  }

  return (
    <div className="no-print flex items-center gap-1">
      {page.canEdit && (
        <Button onClick={onEdit} title="Edit this page (E)">
          <Pencil size={14} /> Edit
        </Button>
      )}
      {user && (
        <IconButton
          label={page.bookmarked ? 'Remove from Saved for later' : 'Save for later'}
          active={page.bookmarked}
          // The label already says which way the button goes.
          aria-pressed={undefined}
          onClick={() => void toggleBookmark()}
        >
          <Bookmark size={16} fill={page.bookmarked ? 'currentColor' : 'none'} />
        </IconButton>
      )}
      <IconButton label="Version history" onClick={onOpenHistory}>
        <History size={16} />
      </IconButton>
      <Menu
        label="Page actions"
        trigger={(p) => (
          <IconButton label="More actions" {...p}>
            <Ellipsis size={16} />
          </IconButton>
        )}
      >
        {(close) => {
          const pick = (fn: () => void) => () => {
            close()
            fn()
          }
          return (
            <>
              <MenuItem icon={<Link2 size={15} />} onSelect={pick(() => void copyLink())}>
                Copy link
              </MenuItem>
              {page.canEdit && (
                <MenuItem
                  icon={<Plus size={15} />}
                  onSelect={pick(() => openDialog({ type: 'new-page', spaceId: page.spaceId, parentId: page.id }))}
                >
                  Add subpage
                </MenuItem>
              )}
              {page.canEdit && (
                <MenuItem icon={<FolderInput size={15} />} onSelect={pick(() => openDialog({ type: 'move', page }))}>
                  Move page
                </MenuItem>
              )}
              {page.canManagePermissions && (
                <MenuItem icon={<Shield size={15} />} onSelect={pick(onOpenAccess)}>
                  Page access
                </MenuItem>
              )}
              <MenuSeparator />
              <MenuLink icon={<FileDown size={15} />} href={exportUrl.page(page.id, 'md')} onSelect={close}>
                Download as Markdown
              </MenuLink>
              <MenuLink icon={<FileCode size={15} />} href={exportUrl.page(page.id, 'html')} onSelect={close}>
                Download as HTML
              </MenuLink>
              {page.canEdit && (
                <>
                  <MenuSeparator />
                  <MenuItem danger icon={<Trash2 size={15} />} onSelect={pick(() => void remove())}>
                    Delete page
                  </MenuItem>
                </>
              )}
            </>
          )
        }}
      </Menu>
    </div>
  )
}
