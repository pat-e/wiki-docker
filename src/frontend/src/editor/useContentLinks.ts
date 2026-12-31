import { useCallback, type MouseEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { openInNewTab } from '@/lib/utils'

export function useContentLinks(editing: boolean) {
  const { settings } = useApp()
  const navigate = useNavigate()
  return useCallback(
    (e: MouseEvent) => {
      const link = (e.target as HTMLElement).closest<HTMLAnchorElement>('.ProseMirror a[href]')
      if (!link || e.defaultPrevented || e.button !== 0) return
      const modified = e.ctrlKey || e.metaKey || e.shiftKey
      if (editing && !modified) return e.preventDefault()
      const url = new URL(link.href, location.href)
      e.preventDefault()
      if (modified || !['http:', 'https:'].includes(url.protocol)) return openInNewTab(url.href)

      if (url.origin === location.origin) {
        if (url.pathname.startsWith('/api/')) return openInNewTab(url.href)
        const samePageAnchor = url.hash && url.pathname === location.pathname && url.search === location.search
        if (samePageAnchor) {
          window.location.assign(url.href)
        } else if (settings.openInternalLinksInNewTab) {
          openInNewTab(url.href)
        } else {
          navigate(url.pathname + url.search + url.hash)
        }
      } else if (settings.openExternalLinksInNewTab) {
        openInNewTab(url.href)
      } else {
        window.location.assign(url.href)
      }
    },
    [editing, navigate, settings],
  )
}
