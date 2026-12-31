import { Globe, Lock, Users, type LucideIcon } from 'lucide-react'
import type { Visibility } from './types'

export const VISIBILITY: Record<Visibility, { label: string; hint: string; icon: LucideIcon; className: string }> = {
  public: {
    label: 'Public',
    hint: 'Anyone can view, including guests',
    icon: Globe,
    className: 'text-public bg-public-soft',
  },
  authenticated: {
    label: 'Members',
    hint: 'Signed-in accounts only',
    icon: Users,
    className: 'text-muted bg-sunken',
  },
  private: {
    label: 'Private',
    hint: 'Only owner & selected people',
    icon: Lock,
    className: 'text-private bg-private-soft',
  },
}

export const VISIBILITY_ORDER: Visibility[] = ['public', 'authenticated', 'private']
