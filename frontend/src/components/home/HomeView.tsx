import { useEffect } from 'react'
import { useApp } from '@/context/AppContext'
import { usePageColumn } from '@/lib/pageWidth'
import { ActivityFeed } from './ActivityFeed'
import { HomeWidgetPanel } from './HomeWidgetPanel'
import { SpacesPanel } from './SpacesPanel'

export function HomeView() {
  const { user, settings } = useApp()
  const column = usePageColumn('max-w-5xl')

  useEffect(() => {
    document.title = settings.siteTitle
  }, [settings.siteTitle])

  return (
    <div className={column}>
      {/* The resizable sidebar determines how much room is available for both columns. */}
      <div className="@container">
        <h1 className="mb-6 text-2xl font-semibold tracking-tight">{settings.siteTitle}</h1>
        <div className="flex flex-col gap-10 @4xl:flex-row @4xl:items-start @4xl:justify-between @6xl:gap-12">
          <div className="w-full @4xl:max-w-[780px] min-w-0 @4xl:flex-1">
            <ActivityFeed />
          </div>
          {/* The rail: every child is a self-contained panel. */}
          <aside aria-label="Panels" className="w-full shrink-0 space-y-8 @4xl:w-[clamp(360px,max(37.5%,100%_-_828px),720px)]">
            <SpacesPanel />
            {user && <HomeWidgetPanel key={user.id} />}
          </aside>
        </div>
      </div>
    </div>
  )
}
