import { useEffect } from 'react'
import { useApp } from '@/context/AppContext'
import { useHomeWidget } from '@/lib/homeWidget'
import { usePageColumn } from '@/lib/pageWidth'
import { ActivityFeed } from './ActivityFeed'
import { HomeWidgetPanel } from './HomeWidgetPanel'

export function HomeView() {
  const { user, settings } = useApp()
  const widget = useHomeWidget()
  const column = usePageColumn('max-w-5xl')

  useEffect(() => {
    document.title = settings.siteTitle
  }, [settings.siteTitle])

  return (
    <div className={column}>
      {/* The resizable sidebar determines how much room is available for both columns. */}
      <div className="@container">
        <div className="mb-6 flex items-center justify-between gap-2">
          <h1 className="text-2xl font-semibold tracking-tight">{settings.siteTitle}</h1>
          {user && widget === 'blank' && <HomeWidgetPanel widget={widget} />}
        </div>
        <div className="flex flex-col gap-10 @4xl:flex-row @4xl:items-start @4xl:justify-between @6xl:gap-12">
          <div className="w-full @4xl:max-w-[780px] min-w-0 @4xl:flex-1">
            <ActivityFeed />
          </div>
          {user && widget !== 'blank' && (
            <aside aria-label="Home widget" className="w-full shrink-0 @4xl:w-[clamp(360px,max(37.5%,100%_-_828px),720px)]">
              <HomeWidgetPanel key={user.id} widget={widget} />
            </aside>
          )}
        </div>
      </div>
    </div>
  )
}
