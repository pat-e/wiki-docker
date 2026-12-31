import { CalendarDays, Image, LayoutGrid, NotebookPen, SquareDashed } from 'lucide-react'
import { HOME_WIDGETS, setHomeWidget, useHomeWidget } from '@/lib/homeWidget'
import { IconButton } from '../ui/Button'
import { Menu, MenuItem } from '../ui/Menu'
import { ActivityHeatmap } from './ActivityHeatmap'
import { PinnedImagePanel } from './PinnedImagePanel'
import { QuickScratchpad } from './QuickScratchpad'

const icons = { blank: SquareDashed, heatmap: CalendarDays, scratchpad: NotebookPen, image: Image }

export function HomeWidgetPanel() {
  const widget = useHomeWidget()
  const picker = (
    <Menu
      label="Home right panel"
      trigger={(props) => (
        <IconButton {...props} size="sm" label="Choose home widget">
          <LayoutGrid size={15} />
        </IconButton>
      )}
    >
      {(close) =>
        HOME_WIDGETS.map(({ value, label }) => {
          const Icon = icons[value]
          return (
            <MenuItem
              key={value}
              checked={widget === value}
              icon={<Icon size={15} />}
              onSelect={() => {
                setHomeWidget(value)
                close()
              }}
            >
              {label}
            </MenuItem>
          )
        })
      }
    </Menu>
  )

  if (widget === 'blank') return <div className="flex justify-end">{picker}</div>

  return (
    <section aria-labelledby="home-widget">
      <div className="mb-3 flex h-7 items-center justify-between">
        <h2 id="home-widget" className="text-base font-semibold">
          {HOME_WIDGETS.find((w) => w.value === widget)?.label}
        </h2>
        {picker}
      </div>
      {widget === 'heatmap' && <ActivityHeatmap />}
      {widget === 'scratchpad' && <QuickScratchpad />}
      {widget === 'image' && <PinnedImagePanel />}
    </section>
  )
}
