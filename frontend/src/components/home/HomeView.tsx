import { FilePlus2 } from 'lucide-react'
import { useEffect } from 'react'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { usePageColumn } from '@/lib/pageWidth'
import { Button } from '../ui/Button'
import { ActivityFeed } from './ActivityFeed'
import { HomeWidgetPanel } from './HomeWidgetPanel'
import { SpacesPanel } from './SpacesPanel'

export function HomeView() {
  const { user, settings } = useApp()
  const { spaces, openDialog } = useWiki()
  const column = usePageColumn('max-w-5xl')

  useEffect(() => {
    document.title = settings.siteTitle
  }, [settings.siteTitle])

  return (
    <div className={column}>
      {/* A container query, because the resizable sidebar decides how much of the window is left for this page.
          The maximum is what both columns need, so on wide monitors they stay together on the left. */}
      <div className="@container max-w-[1248px]">
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <h1 className="text-2xl font-semibold tracking-tight">{settings.siteTitle}</h1>
          {user && spaces && spaces.length > 0 && (
            <Button variant="primary" onClick={() => openDialog({ type: 'new-page' })}>
              <FilePlus2 size={15} /> New page
            </Button>
          )}
        </div>
        <div className="flex flex-col gap-10 @4xl:flex-row @4xl:items-start @6xl:gap-12">
          <div className="w-full max-w-[780px] min-w-0 @4xl:flex-1">
            <ActivityFeed />
          </div>
          {/* The rail: every child is a self-contained panel. */}
          <aside aria-label="Panels" className="w-full shrink-0 space-y-8 @4xl:w-80 @6xl:w-[420px]">
            <SpacesPanel />
            {user && <HomeWidgetPanel key={user.id} />}
          </aside>
        </div>
      </div>
    </div>
  )
}
