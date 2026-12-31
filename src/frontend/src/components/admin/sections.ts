import { Archive, Download, ShieldCheck, SlidersHorizontal, Upload, Users } from 'lucide-react'
import { useLocation, useMatch, useNavigate } from 'react-router-dom'

export const SETTINGS_GROUPS = [
  {
    label: 'Configuration',
    sections: [
      {
        id: 'general',
        label: 'General',
        icon: SlidersHorizontal,
        description: 'Name, guest access, new page defaults, the recycle bin and how links open.',
      },
      { id: 'security', label: 'Security', icon: ShieldCheck, description: 'Rules for account passwords.' },
    ],
  },
  {
    label: 'Users & access',
    sections: [{ id: 'users', label: 'Users', icon: Users, description: 'Who can sign in and what they may do.' }],
  },
  {
    label: 'Data management',
    sections: [
      {
        id: 'backup',
        label: 'Backup & restore',
        icon: Archive,
        description: 'Schedule, download and restore full backups.',
      },
      { id: 'import', label: 'Import', icon: Upload, description: 'Bring content in from another wiki.' },
      { id: 'export', label: 'Export', icon: Download, description: 'Take your content with you as Markdown.' },
    ],
  },
] as const

const SECTIONS = SETTINGS_GROUPS.flatMap((g) => [...g.sections])

export type SettingsSection = (typeof SECTIONS)[number]

export const findSection = (id: string | undefined) => SECTIONS.find((s) => s.id === id)

export const settingsHref = (id: SettingsSection['id']) => `/settings/${id}`

/** Router state of the settings pages: the wiki location to return to. */
export interface SettingsState {
  from?: string
}

/** Where the current location stands with regard to the settings, and how to get in and out of them. */
export function useSettingsNav() {
  const navigate = useNavigate()
  const { pathname, search, hash, state } = useLocation()
  const match = useMatch('/settings/:section?')
  const inSettings = !!match
  const from = (state as SettingsState | null)?.from ?? '/'
  /** To be passed along by every link between settings sections. */
  const linkState: SettingsState = { from: inSettings ? from : pathname + search + hash }

  return {
    inSettings,
    section: findSection(match?.params.section),
    linkState,
    openSettings: () => navigate(settingsHref('general'), { state: linkState }),
    exitSettings: () => navigate(from),
  }
}
