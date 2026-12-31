import { Monitor, Moon, Sun } from 'lucide-react'
import { setTheme, useTheme, type ThemePref } from '@/lib/theme'
import { IconButton } from '../ui/Button'
import { Menu, MenuItem } from '../ui/Menu'

const OPTIONS: { value: ThemePref; label: string; icon: typeof Sun }[] = [
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
  { value: 'system', label: 'Match system', icon: Monitor },
]

export function ThemeToggle() {
  const pref = useTheme()
  const Current = OPTIONS.find((o) => o.value === pref)!.icon
  return (
    <Menu
      label="Theme"
      className="min-w-40"
      trigger={(p) => (
        <IconButton label="Change theme" {...p}>
          <Current size={16} />
        </IconButton>
      )}
    >
      {(close) =>
        OPTIONS.map(({ value, label, icon: Icon }) => (
          <MenuItem
            key={value}
            icon={<Icon size={15} />}
            checked={pref === value}
            onSelect={() => {
              setTheme(value)
              close()
            }}
          >
            {label}
          </MenuItem>
        ))
      }
    </Menu>
  )
}
