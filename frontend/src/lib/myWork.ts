import { Bookmark, History, PencilLine } from 'lucide-react'

export const myWork = [
  { tab: 'visited', list: 'recentlyVisited', label: 'Recently visited', icon: History },
  { tab: 'worked', list: 'recentlyWorkedOn', label: 'Recently worked on', icon: PencilLine },
  { tab: 'saved', list: 'savedForLater', label: 'Saved for later', icon: Bookmark },
] as const

export function currentWork(search: string) {
  const tab = new URLSearchParams(search).get('tab')
  return myWork.find((item) => item.tab === tab) ?? myWork[0]
}
