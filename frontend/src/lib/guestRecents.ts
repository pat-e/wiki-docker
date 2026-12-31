import type { Page, PageSummary } from './types'
import { readStorage, writeStorage } from './utils'

// Signed-in history lives on the server. Only guest visits are stored here, so titles of
// members-only pages never stay behind in the browser after signing out.
const KEY = 'wiki-guest-recents'
const MAX = 12

export function guestRecents(): PageSummary[] {
  return readStorage<PageSummary[]>(KEY, [])
}

export function recordGuestVisit(page: Page) {
  const entry: PageSummary = {
    id: page.id,
    spaceId: page.spaceId,
    spaceSlug: page.spaceSlug,
    spaceName: page.spaceName,
    spaceIcon: page.spaceIcon,
    parentId: page.parentId,
    slug: page.slug,
    title: page.title,
    visibility: page.visibility,
    sortOrder: page.sortOrder,
    version: page.version,
    hasChildren: false,
    updatedByName: page.updatedByName,
    createdAt: page.createdAt,
    updatedAt: page.updatedAt,
    viewedAt: new Date().toISOString(),
  }
  writeStorage(KEY, [entry, ...guestRecents().filter((p) => p.id !== page.id)].slice(0, MAX))
}

export function forgetGuestVisit(pageId: string) {
  writeStorage(
    KEY,
    guestRecents().filter((p) => p.id !== pageId),
  )
}
