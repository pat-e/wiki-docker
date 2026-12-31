import { ChevronRight, LogOut, PanelLeft, Search, Settings, UserRound } from 'lucide-react'
import { Fragment } from 'react'
import { Link, useMatch } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api } from '@/lib/api'
import { unsaved } from '@/lib/unsaved'
import { cx, pageHref, spaceHref } from '@/lib/utils'
import { Avatar } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Menu, MenuItem, MenuSeparator } from '../ui/Menu'
import { settingsHref, useSettingsNav } from '../admin/sections'
import { CreateButton } from './CreateButton'
import { ThemeToggle } from './ThemeToggle'

export function Topbar({ sidebarHidden, onToggleSidebar }: { sidebarHidden: boolean; onToggleSidebar: () => void }) {
  const { user, setLoginOpen } = useApp()
  const { openDialog } = useWiki()
  const { inSettings, openSettings } = useSettingsNav()
  return (
    <header className="topbar flex h-12 shrink-0 items-center gap-1 border-b pr-3 pl-2 lg:pl-4">
      <IconButton label="Show sidebar" onClick={onToggleSidebar} className={cx(!sidebarHidden && 'lg:hidden')}>
        <PanelLeft size={16} />
      </IconButton>
      <CreateButton />
      <Breadcrumbs />
      <IconButton label="Search" onClick={() => openDialog({ type: 'search' })}>
        <Search size={16} />
      </IconButton>
      <ThemeToggle />
      {user?.role === 'admin' && (
        <IconButton
          label="Wiki settings"
          active={inSettings}
          aria-pressed={undefined}
          aria-current={inSettings ? 'page' : undefined}
          onClick={openSettings}
        >
          <Settings size={16} />
        </IconButton>
      )}
      {user ? (
        <UserMenu />
      ) : (
        <Button variant="primary" className="ml-1" onClick={() => setLoginOpen(true)}>
          Sign in
        </Button>
      )}
    </header>
  )
}

function Breadcrumbs() {
  const { spaces, crumbs } = useWiki()
  const match = useMatch('/s/:spaceSlug/*')
  const space = spaces?.find((s) => s.slug === match?.params.spaceSlug)
  const onTrash = !!useMatch('/trash')
  const onPage = !!match?.params['*']
  const { inSettings, section, linkState } = useSettingsNav()
  const isAdmin = useApp().user?.role === 'admin'

  return (
    <nav aria-label="Breadcrumb" className="min-w-0 flex-1 px-1">
      <ol className="flex items-center gap-1 text-[13px] text-muted">
        {inSettings ? (
          <>
            <li className="shrink-0">
              {isAdmin ? (
                <Link
                  to={settingsHref('general')}
                  state={linkState}
                  className="block rounded px-1 py-0.5 hover:bg-sunken hover:text-ink"
                >
                  Wiki settings
                </Link>
              ) : (
                <span className="px-1">Wiki settings</span>
              )}
            </li>
            {isAdmin && section && (
              <>
                <li aria-hidden className="shrink-0 text-faint">
                  <ChevronRight size={13} />
                </li>
                <li className="min-w-0">
                  <span aria-current="page" className="block truncate px-1 text-ink">
                    {section.label}
                  </span>
                </li>
              </>
            )}
          </>
        ) : space ? (
          <>
            <li className={cx('min-w-0 max-w-44', onPage && 'max-sm:hidden')}>
              <Link to={spaceHref(space.slug)} className="block truncate rounded px-1 py-0.5 hover:bg-sunken hover:text-ink">
                {space.icon} {space.name}
              </Link>
            </li>
            {onPage &&
              crumbs.map((c, i) => {
                const last = i === crumbs.length - 1
                return (
                  <Fragment key={c.id}>
                    <li aria-hidden className="shrink-0 text-faint max-sm:hidden">
                      <ChevronRight size={13} />
                    </li>
                    <li className={cx('min-w-0', last ? 'max-w-72' : 'max-w-44 max-sm:hidden')}>
                      {last ? (
                        <span aria-current="page" className="block truncate px-1 text-ink">
                          {c.title}
                        </span>
                      ) : (
                        <Link
                          to={pageHref(space.slug, c.slug)}
                          className="block truncate rounded px-1 py-0.5 hover:bg-sunken hover:text-ink"
                        >
                          {c.title}
                        </Link>
                      )}
                    </li>
                  </Fragment>
                )
              })}
          </>
        ) : (
          <li className="px-1">{onTrash ? 'Recycle bin' : 'Home'}</li>
        )}
      </ol>
    </nav>
  )
}

function UserMenu() {
  const { user, signedOut } = useApp()
  const { openDialog } = useWiki()
  const { inSettings, openSettings } = useSettingsNav()
  const { confirm, toastError } = useFeedback()
  if (!user) return null

  const signOut = async () => {
    if (unsaved.get()) {
      const ok = await confirm({
        title: 'Sign out without saving?',
        body: 'The page you are editing has unsaved changes. Signing out discards them.',
        confirmLabel: 'Discard and sign out',
        cancelLabel: 'Keep editing',
        danger: true,
      })
      if (!ok) return
    }
    try {
      await api.logout()
      unsaved.set(false)
      signedOut()
    } catch (err) {
      toastError(err)
    }
  }

  return (
    <Menu
      label="Account"
      trigger={(p) => (
        <button
          type="button"
          {...p}
          aria-label={`Account menu for ${user.displayName}`}
          className="ml-1 rounded-full p-1 hover:bg-sunken"
        >
          <Avatar name={user.displayName} />
        </button>
      )}
    >
      {(close) => {
        const pick = (fn: () => void) => () => {
          close()
          fn()
        }
        return (
          <>
            <div className="px-2.5 py-1.5">
              <p className="truncate font-medium">{user.displayName}</p>
              <p className="truncate text-[13px] text-muted">{user.email || `@${user.username}`}</p>
            </div>
            <MenuSeparator />
            <MenuItem icon={<UserRound size={15} />} onSelect={pick(() => openDialog({ type: 'account' }))}>
              Your account
            </MenuItem>
            {user.role === 'admin' && (
              <MenuItem icon={<Settings size={15} />} onSelect={pick(() => {
                  if (!inSettings) openSettings()
                })}>
                Wiki settings
              </MenuItem>
            )}
            <MenuSeparator />
            <MenuItem icon={<LogOut size={15} />} onSelect={pick(() => void signOut())}>
              Sign out
            </MenuItem>
          </>
        )
      }}
    </Menu>
  )
}
