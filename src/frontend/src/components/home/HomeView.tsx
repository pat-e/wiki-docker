import { useEffect } from 'react'
import { useApp } from '@/context/AppContext'
import { useHomeWidget } from '@/lib/homeWidget'
import { usePageColumn } from '@/lib/pageWidth'
import { cx } from '@/lib/utils'
import { ActivityFeed } from './ActivityFeed'
import { HomeWidgetPanel } from './HomeWidgetPanel'

export function HomeView() {
  const { user, settings } = useApp()
  const widget = useHomeWidget()
  const column = usePageColumn('max-w-5xl')
  const split = !!user && widget !== 'blank'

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
        {/* Equal halves around a middle gap that grows with the width, up to 7rem. */}
        <div
          className={cx(
            'grid grid-cols-1 items-start gap-y-10',
            split && '@4xl:grid-cols-2 @4xl:gap-x-[clamp(2rem,5cqi,7rem)]',
          )}
        >
          <div className="min-w-0">
            <ActivityFeed />
          </div>
          {split && (
            <aside aria-label="Home widget" className="min-w-0">
              <HomeWidgetPanel key={user.id} widget={widget} />
            </aside>
          )}
        </div>
      </div>
    </div>
  )
}
