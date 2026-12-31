import { ArrowDownAZ, ArrowLeft, ChevronsUpDown, GripVertical, House, PanelLeftClose, Plus, Search, Settings2, Trash2 } from 'lucide-react'
import { Link, NavLink, useLocation, useMatch, useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api } from '@/lib/api'
import { currentWork, myWork } from '@/lib/myWork'
import type { SortMode } from '@/lib/types'
import { cx, modKey, spaceHref } from '@/lib/utils'
import { SETTINGS_GROUPS, settingsHref, useSettingsNav } from '../admin/sections'
import { Kbd, Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Menu, MenuItem, MenuSeparator } from '../ui/Menu'
import { PageTree } from './PageTree'

const rowClass = 'flex h-8 w-full items-center gap-2.5 rounded-md px-2 text-muted hover:bg-sunken hover:text-ink'

export function Sidebar({ onCollapse }: { onCollapse: () => void }) {
  const { user } = useApp()
  const { inSettings } = useSettingsNav()
  return (
    <div className="flex h-full flex-col">
      <SidebarHeader onCollapse={onCollapse} />
      {inSettings && user?.role === 'admin' ? <AdminNav /> : <WikiNav />}
    </div>
  )
}

function SidebarHeader({ onCollapse }: { onCollapse: () => void }) {
  const { settings } = useApp()
  return (
    <div className="flex h-12 shrink-0 items-center gap-2 pr-2 pl-4">
      <Link to="/" className="flex min-w-0 flex-1 items-center gap-2 font-semibold">
        <img src="/favicon.svg" alt="" className="size-5" />
        <span className="truncate">{settings.siteTitle}</span>
      </Link>
      <IconButton label="Hide sidebar" onClick={onCollapse}>
        <PanelLeftClose size={16} />
      </IconButton>
    </div>
  )
}

function AdminNav() {
  const { section, linkState, exitSettings } = useSettingsNav()
  return (
    <>
      <div className="shrink-0 px-2 pb-3">
        <Button className="w-full" onClick={exitSettings}>
          <ArrowLeft size={15} /> Exit settings
        </Button>
      </div>
      <nav aria-label="Administration" className="min-h-0 flex-1 overflow-y-auto border-t px-2 pt-3 pb-6">
        {SETTINGS_GROUPS.map((group) => (
          <div key={group.label} className="space-y-px pb-3">
            <h2 className="px-2 pb-1 text-xs font-medium tracking-wide text-faint uppercase">{group.label}</h2>
            {group.sections.map((item) => (
              <Link
                key={item.id}
                to={settingsHref(item.id)}
                state={linkState}
                aria-current={section?.id === item.id ? 'page' : undefined}
                className={cx(rowClass, section?.id === item.id && 'bg-sunken text-ink')}
              >
                <item.icon size={15} /> {item.label}
              </Link>
            ))}
          </div>
        ))}
      </nav>
    </>
  )
}

function WikiNav() {
  const { user } = useApp()
  const { pathname, search } = useLocation()
  const spaceRoute = useMatch('/s/:spaceSlug/:pageSlug?')
  const permalink = useMatch('/p/:id')
  const inSpace = !!(spaceRoute || permalink)
  const active = pathname === '/' && user ? currentWork(search) : null
  const { spaces, currentSpace, tree, openDialog } = useWiki()

  return (
    <>
      <div className="space-y-px px-2 pb-3">
        <Link to="/" className={cx(rowClass, pathname === '/' && !user && 'bg-sunken text-ink')}>
          <House size={15} /> Home
        </Link>
        <button type="button" className={rowClass} onClick={() => openDialog({ type: 'search' })}>
          <Search size={15} />
          <span className="flex-1 text-left">Search</span>
          <Kbd>{modKey} K</Kbd>
        </button>
        {user && (
          <NavLink to="/trash" className={({ isActive }) => cx(rowClass, isActive && 'bg-sunken text-ink')}>
            <Trash2 size={15} /> Recycle bin
          </NavLink>
        )}
      </div>

      {!inSpace && user && (
        <nav aria-label="My work" className="space-y-px px-2 pb-3">
          <h2 className="px-2 pb-1 text-xs font-medium tracking-wide text-faint uppercase">My work</h2>
          {myWork.map((item) => (
            <Link
              key={item.tab}
              to={`/?tab=${item.tab}`}
              aria-current={active === item ? 'page' : undefined}
              className={cx(rowClass, active === item && 'bg-sunken text-ink')}
            >
              <item.icon size={15} /> {item.label}
            </Link>
          ))}
        </nav>
      )}

      <div className="flex min-h-0 flex-1 flex-col border-t pt-3">
        {inSpace ? (
          <SpaceHeader />
        ) : (
          <div className="flex h-7 shrink-0 items-center justify-between pr-2 pl-4">
            <h2 className="text-xs font-medium tracking-wide text-faint uppercase">Spaces</h2>
            {user && (
              <IconButton label="New space" size="xs" onClick={() => openDialog({ type: 'space' })}>
                <Plus size={15} />
              </IconButton>
            )}
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-6">
          {(!spaces || (inSpace && currentSpace && !tree)) && (
            <div className="space-y-2 px-2 pt-2">
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="h-4 w-1/2" />
              <Skeleton className="h-4 w-2/3" />
            </div>
          )}
          {spaces?.length === 0 && (
            <p className="px-2 py-2 text-[13px] text-muted">
              {user ? 'Create a space to start adding pages.' : 'No public pages yet.'}
            </p>
          )}
          {inSpace ? (
            currentSpace && tree && <PageTree key={currentSpace.id} space={currentSpace} tree={tree} />
          ) : (
            <nav aria-label="Spaces" className="space-y-px">
              {spaces?.map((space) => (
                <Link key={space.id} to={spaceHref(space.slug)} className={rowClass} title={space.name}>
                  <span className="shrink-0 text-base leading-none">{space.icon}</span>
                  <span className="flex-1 truncate">{space.name}</span>
                  <span className="text-xs text-faint">{space.pageCount ?? 0}</span>
                </Link>
              ))}
            </nav>
          )}
        </div>
      </div>
    </>
  )
}

function SpaceHeader() {
  const { user } = useApp()
  const { currentSpace, openDialog } = useWiki()

  return (
    <>
      <SpaceSwitcher />
      {currentSpace && (
        <div className="flex h-8 shrink-0 items-center gap-1 pr-2 pl-4">
          <span className="flex-1 text-xs font-medium text-faint">Pages</span>
          {user && <SortToggle spaceId={currentSpace.id} mode={currentSpace.sortMode} />}
          {user && (
            <IconButton
              label="New page in this space"
              size="xs"
              onClick={() => openDialog({ type: 'new-page', spaceId: currentSpace.id, parentId: null })}
            >
              <Plus size={15} />
            </IconButton>
          )}
        </div>
      )}
    </>
  )
}

function SpaceSwitcher() {
  const { user } = useApp()
  const { spaces, currentSpace, openDialog } = useWiki()
  const navigate = useNavigate()
  if (!spaces || (spaces.length === 0 && !user)) return null

  return (
    <div className="flex shrink-0 items-center gap-1 px-2 pb-1">
      <Menu
        label="Spaces"
        align="start"
        className="w-64"
        trigger={(p) => (
          <button
            type="button"
            {...p}
            className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 text-left hover:bg-sunken"
          >
            <span className="text-base leading-none">{currentSpace?.icon ?? '📚'}</span>
            <span className="min-w-0 flex-1 truncate font-medium">{currentSpace?.name ?? 'No spaces yet'}</span>
            <ChevronsUpDown size={14} className="shrink-0 text-faint" />
          </button>
        )}
      >
        {(close) => (
          <>
            {spaces.map((s) => (
              <MenuItem
                key={s.id}
                icon={<span className="text-base leading-none">{s.icon}</span>}
                checked={s.id === currentSpace?.id}
                onSelect={() => {
                  close()
                  navigate(spaceHref(s.slug))
                }}
              >
                <span className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate">{s.name}</span>
                  <span className="text-xs font-normal text-faint">{s.pageCount ?? 0}</span>
                </span>
              </MenuItem>
            ))}
            {user && (
              <>
                {spaces.length > 0 && <MenuSeparator />}
                <MenuItem
                  icon={<Plus size={15} />}
                  onSelect={() => {
                    close()
                    openDialog({ type: 'space' })
                  }}
                >
                  New space
                </MenuItem>
              </>
            )}
          </>
        )}
      </Menu>
      {user && currentSpace && (
        <IconButton label="Space settings" onClick={() => openDialog({ type: 'space', space: currentSpace })}>
          <Settings2 size={15} />
        </IconButton>
      )}
    </div>
  )
}

function SortToggle({ spaceId, mode }: { spaceId: string; mode: SortMode }) {
  const { refresh } = useWiki()
  const { toastError } = useFeedback()
  const set = async (sortMode: SortMode) => {
    if (sortMode === mode) return
    try {
      await api.updateSpace(spaceId, { sortMode })
      refresh()
    } catch (err) {
      toastError(err)
    }
  }
  const option = (value: SortMode, label: string, hint: string, icon: React.ReactNode) => (
    <button
      type="button"
      aria-pressed={mode === value}
      title={hint}
      onClick={() => void set(value)}
      className={cx(
        'inline-flex h-5 items-center gap-1 rounded px-1.5 text-xs',
        mode === value ? 'bg-canvas font-medium text-ink shadow-xs dark:bg-line-strong' : 'text-muted hover:text-ink',
      )}
    >
      {icon}
      {label}
    </button>
  )
  return (
    <div role="group" aria-label="Sort pages" className="flex rounded-md bg-sunken p-0.5">
      {option('alpha', 'A–Z', 'Sort pages alphabetically', <ArrowDownAZ size={12} />)}
      {option('manual', 'Manual', 'Use the order you drag pages into', <GripVertical size={12} />)}
    </div>
  )
}
