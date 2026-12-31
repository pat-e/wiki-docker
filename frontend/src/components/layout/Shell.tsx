import { useEffect, useState, type ReactNode } from 'react'
import { useLocation } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { cx, readStorage, writeStorage } from '@/lib/utils'
import { AccountModal } from '../auth/AccountModal'
import { AdminModal } from '../auth/AdminModal'
import { LoginModal } from '../auth/LoginModal'
import { MovePageModal } from '../page/MovePageModal'
import { NewPageModal } from '../page/NewPageModal'
import { SearchModal } from '../search/SearchModal'
import { SpaceModal } from '../spaces/SpaceModal'
import { Sidebar } from './Sidebar'
import { SidebarFrame } from './SidebarFrame'
import { Topbar } from './Topbar'

export function Shell({ children }: { children: ReactNode }) {
  const { loginOpen } = useApp()
  const { openDialog } = useWiki()
  const { pathname } = useLocation()
  const [collapsed, setCollapsed] = useState(() => readStorage('wiki-sidebar-collapsed', false))
  const [drawer, setDrawer] = useState(false)

  useEffect(() => setDrawer(false), [pathname])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'k') return
      e.preventDefault()
      if (!document.querySelector('dialog[open]')) openDialog({ type: 'search' })
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [openDialog])

  const toggleSidebar = () => {
    if (window.matchMedia('(min-width: 64rem)').matches) {
      setCollapsed(!collapsed)
      writeStorage('wiki-sidebar-collapsed', !collapsed)
    } else {
      setDrawer((d) => !d)
    }
  }

  return (
    <div className="flex h-dvh overflow-hidden">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-raised focus:px-3 focus:py-2"
      >
        Skip to content
      </a>
      {drawer && <div className="fixed inset-0 z-30 bg-black/40 lg:hidden" onClick={() => setDrawer(false)} />}
      <SidebarFrame
        className={cx(
          'z-40 shrink-0 border-r bg-sidebar max-lg:fixed max-lg:inset-y-0 max-lg:left-0 max-lg:max-w-[85vw]',
          !drawer && 'max-lg:hidden',
          collapsed && 'lg:hidden',
        )}
      >
        <Sidebar onCollapse={toggleSidebar} />
      </SidebarFrame>
      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar sidebarHidden={collapsed} onToggleSidebar={toggleSidebar} />
        <main id="main" tabIndex={-1} className="app-scroll min-h-0 flex-1 overflow-y-auto outline-none">
          {children}
        </main>
      </div>
      <Dialogs />
      {loginOpen && <LoginModal />}
    </div>
  )
}

function Dialogs() {
  const { dialog, closeDialog } = useWiki()
  switch (dialog?.type) {
    case 'search':
      return <SearchModal onClose={closeDialog} />
    case 'account':
      return <AccountModal onClose={closeDialog} />
    case 'admin':
      return <AdminModal onClose={closeDialog} />
    case 'space':
      return <SpaceModal space={dialog.space} onClose={closeDialog} />
    case 'new-page':
      return <NewPageModal spaceId={dialog.spaceId} parentId={dialog.parentId ?? null} onClose={closeDialog} />
    case 'move':
      return <MovePageModal page={dialog.page} onClose={closeDialog} />
    default:
      return null
  }
}
