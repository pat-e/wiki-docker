import { useCallback, type MouseEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { openInNewTab } from '@/lib/utils'

/**
 * Click handling for links in page content: wiki links stay in the app, everything else opens in a
 * new tab. While editing, a plain click only places the cursor and Ctrl/Cmd+click follows the link.
 */
export function useContentLinks(editing: boolean) {
  const navigate = useNavigate()
  return useCallback(
    (e: MouseEvent) => {
      const link = (e.target as HTMLElement).closest<HTMLAnchorElement>('.ProseMirror a[href]')
      if (!link || e.defaultPrevented || e.button !== 0) return
      const modified = e.ctrlKey || e.metaKey
      if (editing && !modified) return e.preventDefault()
      const url = new URL(link.href, location.href)
      e.preventDefault()
      const inWiki = url.origin === location.origin && !url.pathname.startsWith('/api/')
      if (inWiki && !modified && !e.shiftKey) navigate(url.pathname + url.search + url.hash)
      else openInNewTab(url.href)
    },
    [editing, navigate],
  )
}
