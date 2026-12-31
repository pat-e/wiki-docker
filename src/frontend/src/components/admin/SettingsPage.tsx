import { LogOut } from 'lucide-react'
import { useEffect } from 'react'
import { Navigate, useLocation, useParams } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { usePageColumn } from '@/lib/pageWidth'
import { cx } from '@/lib/utils'
import { BackupPanel } from '../auth/BackupPanel'
import { ImportPanel } from '../auth/ImportPanel'
import { Problem } from '../page/PageProblem'
import { Button } from '../ui/Button'
import { ExportSettings } from './ExportSettings'
import { GeneralSettings } from './GeneralSettings'
import { findSection, settingsHref, useSettingsNav, type SettingsSection } from './sections'
import { SecuritySettings } from './SecuritySettings'
import { UsersSettings } from './UsersSettings'

const CONTENT: Record<SettingsSection['id'], () => React.ReactNode> = {
  general: GeneralSettings,
  security: SecuritySettings,
  users: UsersSettings,
  backup: BackupPanel,
  import: ImportPanel,
  export: ExportSettings,
}

export function SettingsPage() {
  const { user, setLoginOpen } = useApp()
  const { state } = useLocation()
  const section = findSection(useParams().section)

  if (user?.role !== 'admin') {
    return (
      <Problem
        title="Administrator access required"
        action={
          !user && (
            <Button variant="primary" onClick={() => setLoginOpen(true)}>
              Sign in
            </Button>
          )
        }
      >
        Only administrators can open the wiki settings.
      </Problem>
    )
  }
  if (!section) return <Navigate to={settingsHref('general')} replace state={state} />
  // Keyed so that nothing of one section's form or scroll position carries over to another.
  return <Section key={section.id} section={section} />
}

function Section({ section }: { section: SettingsSection }) {
  const { settings } = useApp()
  const { exitSettings } = useSettingsNav()
  const column = usePageColumn('max-w-4xl')
  const Content = CONTENT[section.id]

  useEffect(() => {
    document.title = `${section.label} · Wiki settings · ${settings.siteTitle}`
  }, [section.label, settings.siteTitle])

  useEffect(() => {
    // The braces matter: newer browsers return a promise here, which React would take for a cleanup function.
    document.getElementById('main')?.scrollTo(0, 0)
  }, [])

  return (
    <>
      <div className="no-print sticky top-0 z-10 border-b bg-canvas">
        <div className="flex min-h-12 items-center justify-between gap-3 bg-accent-soft px-4 py-2 sm:px-10">
          <p className="flex min-w-0 items-center gap-2">
            <span className="shrink-0 font-semibold">Wiki administration</span>
            <span className="truncate text-muted max-sm:hidden">· {section.label}</span>
          </p>
          <Button size="sm" onClick={exitSettings}>
            <LogOut size={14} /> Exit settings
          </Button>
        </div>
      </div>
      <div className={cx(column, 'max-w-4xl')}>
        <header className="mb-6">
          <h1 className="text-xl font-semibold">{section.label}</h1>
          <p className="mt-1 text-muted">{section.description}</p>
        </header>
        <Content />
      </div>
    </>
  )
}

