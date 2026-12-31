import { Plus } from 'lucide-react'
import { useCallback, useEffect } from 'react'
import { useMatch } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { isTypingTarget } from '@/lib/utils'
import { Button } from '../ui/Button'

/**
 * "Create" in the top bar, also on the C key: a subpage of the page being read, else a top-level page in the
 * space on screen (on Home, the one shown in the sidebar).
 */
export function CreateButton() {
  const { user } = useApp()
  const { currentSpace, openPage, openDialog } = useWiki()
  const onHome = !!useMatch('/')
  const spaceSlug = useMatch('/s/:spaceSlug')?.params.spaceSlug
  const onPage = !!useMatch('/s/:spaceSlug/:pageSlug')

  const onSpace = !!spaceSlug && currentSpace?.slug === spaceSlug
  const shown = !!user && !!currentSpace && (onHome || onSpace || (onPage && !openPage?.editing))
  // A page that is still loading has no target yet; creating at the top level instead would be a surprise.
  const spaceId = onPage ? openPage?.spaceId : currentSpace?.id
  const ready = shown && !!spaceId
  // Adding a subpage takes the right to edit its parent.
  const parent = onPage && openPage?.canEdit ? openPage : null
  const parentId = parent?.id ?? null

  const create = useCallback(
    () => openDialog({ type: 'new-page', spaceId, parentId }),
    [openDialog, spaceId, parentId],
  )

  useEffect(() => {
    if (!ready) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'c' || e.ctrlKey || e.metaKey || e.altKey || e.repeat) return
      if (isTypingTarget(e.target)) return
      // Keeps the letter out of the title field that is about to take focus.
      e.preventDefault()
      create()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [ready, create])

  if (!shown) return null
  const label = parent ? `Create subpage under “${parent.title}”` : 'Create page'
  return (
    <Button
      variant="primary"
      className="mr-1 max-sm:w-8 max-sm:px-0"
      onClick={create}
      disabled={!ready}
      aria-label={label}
      aria-keyshortcuts="c"
      title={`${label} (C)`}
    >
      <Plus size={15} />
      <span className="max-sm:hidden">Create</span>
    </Button>
  )
}
